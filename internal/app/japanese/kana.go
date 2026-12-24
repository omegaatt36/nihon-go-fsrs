package japanese

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type KanaQuizView struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Prompt    string
	Answer    string
	Options   []string
	// Canonical regardless of direction, so the result can show them.
	Romaji string
	Glyph  string
	// Canonical item identity; the stored direction also distinguishes the script.
	Hiragana string
	// Audio and PromptAudio drive the listening direction's pre-answer clip.
	Audio       string
	PromptAudio bool
	NextHref    string
	// Round-tripped with the answer so handleAnswer can send the learner
	// back to the queue instead of rebuilding this drill's next URL.
	FromDueQueue bool
}

// kanaPromptAudio reports whether the question may play the kana's clip before
// the answer: the listening prompt is the clip, and the writing prompt is the
// romaji the clip only repeats. The other prompts would give the answer away.
func kanaPromptAudio(d domain.Direction) bool {
	return d == domain.DirectionListening || d == domain.DirectionWriting
}

// Forwards input=type only when the current phase was typed, keeping the next question typed.
func kanaNextHref(mode domain.Mode, direction domain.Direction, set domain.KanaSet, input webpart.InputMode) string {
	s := "/ui/quiz?mode=" + string(mode) + "&direction=" + string(direction) + "&set=" + string(set)
	if input == webpart.InputType {
		s += "&input=type"
	}
	return s
}

type KanaAnswerView struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Input     webpart.InputMode
	Correct   bool
	Romaji    string
	Glyph     string
	Picked    string
	NextHref  string
	// Identifies missed items for the client-side session summary.
	// retry list without deriving it from Glyph, which follows Mode.
	ItemKey string
	// Keyed off ItemKey, the hiragana spelling the audio table indexes. Empty renders
	// the speechSynthesis button instead.
	Audio string
}

// answer scores the answer against the kana table entry the form names.
func (d kanaDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.KanaSet(r.PostFormValue("set"))
	if !set.Valid() {
		set = domain.SetAll
	}
	q, ok := d.Quiz.Answer(r.PostFormValue("key"), domain.Mode(r.PostFormValue("mode")), domain.Direction(r.PostFormValue("direction")))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	mode, direction := q.Mode, q.Direction
	picked := r.PostFormValue("picked")
	input := webpart.InputMode(r.PostFormValue("input"))
	isCorrect := webpart.SameAnswer(picked, q.Answer)

	if !d.RecordAnswer(w, r, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), q.Hiragana, isCorrect, input.History()) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), q.Hiragana, q.Answer)
	}

	nextHref := kanaNextHref(mode, direction, set, input)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	if err := d.RenderAnswer(w, r, userID, "result", isCorrect, KanaAnswerView{
		Mode:      mode,
		Direction: direction,
		Set:       set,
		Input:     input,
		Correct:   isCorrect,
		Romaji:    q.Romaji,
		Glyph:     q.Glyph,
		Picked:    picked,
		NextHref:  nextHref,
		ItemKey:   q.Hiragana,
		Audio:     q.Audio,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// serve asks the kana drill, which is also what /ui/quiz asks
// when the kind names no other drill.
func (d kanaDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	mode := domain.Mode(r.URL.Query().Get("mode"))
	direction := domain.Direction(r.URL.Query().Get("direction"))
	if !direction.Valid() {
		// Resolve before Generate runs so the picker scopes progress lookups to the same bucket.
		direction = domain.DirectionForward
	}
	set := domain.KanaSet(r.URL.Query().Get("set"))
	// Resolve before the picker so it reads the progress bucket the answer is recorded in.
	mode = set.PracticeMode(mode)
	input := webpart.InputMode(r.URL.Query().Get("input"))

	pick := d.Scheduler().KanaPicker(r.Context(), userID, direction, time.Now(), mode)
	if focus := r.URL.Query().Get("focus"); focus != "" {
		// /ui/review retry links target one missed item.
		pick = practice.Focus[domain.Kana](focus)
	}
	q, ok, err := d.Quiz.GeneratePlanned(mode, direction, set, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}

	if q.Direction == domain.DirectionWriting {
		// A drawing is the answer; there is no typed form of it.
		input = webpart.InputChoice
	}
	tmpl := "quiz"
	if input == webpart.InputType {
		tmpl = "type_kana"
	}

	if err := d.Render(w, r, tmpl, KanaQuizView{
		Mode:        q.Mode,
		Direction:   q.Direction,
		Set:         q.Set,
		Prompt:      q.Prompt,
		Answer:      q.Answer,
		Options:     q.Options,
		Romaji:      q.Romaji,
		Glyph:       q.Glyph,
		Hiragana:    q.Hiragana,
		Audio:       q.Audio,
		PromptAudio: kanaPromptAudio(q.Direction),
		NextHref:    kanaNextHref(q.Mode, q.Direction, q.Set, input),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// kanaDrill is the kana drill over the loaded catalog.
type kanaDrill struct {
	webpart.Host
	webpart.QuizContent[practice.Quiz]
}

func newKanaDrill(h webpart.Host, quiz *practice.Quiz) webpart.Drill {
	d := kanaDrill{h, webpart.NewQuizContent("kana", quiz, func() []string { return quiz.PoolKeys(domain.SetAll) })}
	return webpart.Drill{
		Kind:    domain.ItemKana,
		Title:   "五十音",
		TitleEN: "Kana",
		Typable: func(string) bool { return true },
		// Built from static tables, so always available.
		Enabled:   func(http.ResponseWriter, *http.Request) bool { return true },
		Available: func() bool { return true },
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemKana, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return kanaAskable },
		Ask:     d.ask,
		RetryHref: func(key, direction string, typed bool) string {
			mode, dir := domain.ParseKanaProgressDirection(direction)
			if domain.IsLoanwordKey(key) {
				// A hiragana retry could not ask a katakana-only sound.
				mode = domain.ModeKatakana
			}
			href := "/ui/quiz?mode=" + string(mode) + "&direction=" + url.QueryEscape(string(dir)) + "&set=all&focus=" + url.QueryEscape(key)
			if typed {
				href += "&input=type"
			}
			return href
		},
		AgainHref: func(r *http.Request) string {
			mode := domain.Mode(r.PostFormValue("mode"))
			if !mode.Valid() {
				mode = domain.ModeHiragana
			}
			direction := domain.Direction(r.PostFormValue("direction"))
			if !direction.Valid() {
				direction = domain.DirectionForward
			}
			set := domain.KanaSet(r.PostFormValue("set"))
			if !set.Valid() {
				set = domain.SetAll
			}
			input := webpart.InputMode(r.PostFormValue("input"))
			return kanaNextHref(mode, direction, set, input)
		},
	}
}

var kanaKeys = func() map[string]struct{} {
	keys := make(map[string]struct{}, len(domain.All))
	for _, k := range domain.All {
		keys[k.ItemKey()] = struct{}{}
	}
	return keys
}()

func kanaAskable(d practice.DueItem) (bool, error) {
	if _, ok := kanaKeys[d.ItemKey]; !ok {
		return false, nil
	}
	// Loanword sounds are practised and recorded in katakana only; a hiragana
	// row for one is a leftover the hiragana pool can no longer ask.
	mode, _ := domain.ParseKanaProgressDirection(d.Direction)
	return mode == domain.ModeKatakana || !domain.IsLoanwordKey(d.ItemKey), nil
}

func (d kanaDrill) ask(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	mode, direction := domain.ParseKanaProgressDirection(due.Direction)
	q := d.Quiz.Generate(mode, direction, domain.SetAll, practice.Focus[domain.Kana](due.ItemKey))
	tmpl := "quiz"
	if d.AnswersTyped(r, userID, domain.ItemKana, due.Direction) && q.Direction != domain.DirectionWriting {
		tmpl = "type_kana"
	}
	if err := d.Render(w, r, tmpl, KanaQuizView{
		Mode:         q.Mode,
		Direction:    q.Direction,
		Set:          q.Set,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		Romaji:       q.Romaji,
		Glyph:        q.Glyph,
		Hiragana:     q.Hiragana,
		Audio:        q.Audio,
		PromptAudio:  kanaPromptAudio(q.Direction),
		NextHref:     nextHref,
		FromDueQueue: queue,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (kana)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
