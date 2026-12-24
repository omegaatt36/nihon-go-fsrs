package japanese

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// kanjiInfo is what both the question and the result show about one kanji.
type kanjiInfo struct {
	// Char is the kanji; the reading question shows it, the others ask for it.
	Char      string
	Meaning   string
	MeaningEN string
	// On and Kun list the readings in display form (た（べる）).
	On      []string
	Kun     []string
	Strokes int
	Level   domain.JLPTLevel
	// Speech is the hiragana to speak for the kanji's taught reading.
	Speech string
}

func kanjiInfoOf(k domain.Kanji) kanjiInfo {
	info := kanjiInfo{
		Char:      k.Char,
		Meaning:   k.Meaning,
		MeaningEN: k.MeaningEN,
		On:        k.OnReadings(),
		Kun:       k.KunReadings(),
		Strokes:   k.Strokes,
		Level:     k.Level,
	}
	if primary := k.PrimaryReadings(); len(primary) > 0 {
		info.Speech = domain.KanjiReadingSound(primary[0])
	}
	return info
}

// KanjiQuizView is one kanji question. For the pick and write directions the
// prompt is the readings and Kanji.Char is the answer, so the frontend shows
// only the meaning and readings before the answer.
type KanjiQuizView struct {
	Direction domain.KanjiDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	Options   []string
	Accepted  []string
	ItemKey   string
	Kanji     kanjiInfo
	NextHref  string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

type KanjiAnswerView struct {
	Direction domain.KanjiDirection
	Set       domain.WordSet
	Correct   bool
	Picked    string
	Answer    string
	Accepted  []string
	Kanji     kanjiInfo
	// Examples are catalog words spelled with the kanji, easiest first.
	Examples []domain.Word
	Speech   string
	// Mandarin links the kanji's Chinese sound to its on'yomi. It is set only
	// after a miss, when a learner who reads Chinese needs a way to recall it.
	Mandarin *mandarinView `json:",omitempty"`
	NextHref string
}

// mandarinView is a kanji's Mandarin reading and the on'yomi rules it follows.
type mandarinView struct {
	Pinyin string
	Hints  []domain.MandarinHint
}

// mandarinAfterMiss returns the Mandarin hint for k after a wrong answer, or
// nil after a right one or when k has neither pinyin nor a rule.
func mandarinAfterMiss(k domain.Kanji, correct bool) *mandarinView {
	if correct {
		return nil
	}
	hints := k.MandarinHints()
	if k.Pinyin == "" && len(hints) == 0 {
		return nil
	}
	return &mandarinView{Pinyin: k.Pinyin, Hints: hints}
}

func kanjiSetOf(v string) domain.WordSet {
	set := domain.WordSet(v)
	if !set.Valid() {
		return domain.SetN5
	}
	return set
}

func kanjiNextHref(direction domain.KanjiDirection, set domain.WordSet) string {
	return "/ui/quiz?kind=kanji&direction=" + url.QueryEscape(string(direction)) + "&set=" + url.QueryEscape(string(set))
}

func kanjiQuestionView(q practice.KanjiQuestion, nextHref string, fromDueQueue bool) KanjiQuizView {
	options := q.Options
	if options == nil {
		options = []string{}
	}
	return KanjiQuizView{
		Direction:    q.Direction,
		Set:          q.Set,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      options,
		Accepted:     q.Accepted,
		ItemKey:      q.Item.ItemKey(),
		Kanji:        kanjiInfoOf(q.Item),
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
}

func (d kanjiDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
		return
	}
	direction := domain.KanjiDirection(r.URL.Query().Get("direction")).Default()
	set := kanjiSetOf(r.URL.Query().Get("set"))
	now := time.Now()
	pick := d.Scheduler().KanjiPicker(r.Context(), userID, direction, now)
	poolSet := set
	if focus := r.URL.Query().Get("focus"); focus != "" {
		// A retry link names its kanji; widen to every level so it is always found.
		set, poolSet = domain.SetAllWords, domain.SetAllWords
		pick = practice.Focus[domain.Kanji](focus)
	} else if scope, ok := d.TextbookScope(r.Context(), userID); ok && len(scope.Kanji) > 0 {
		// A textbook focus drills the kanji its words have taught, at any level.
		poolSet = domain.SetAllWords
		pick = practice.ScopedPick(func(k domain.Kanji) bool { return scope.Kanji[k.Char] }, pick)
	}
	q, ok, err := d.Quiz.Generate(direction, poolSet, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderNothingToAsk(w, r, userID, now, d.renderUnavailable)
		return
	}
	view := kanjiQuestionView(q, kanjiNextHref(direction, set), false)
	view.Set = set
	if err := d.Render(w, r, "kanji_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render kanji quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d kanjiDrill) renderUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := d.Render(w, r, "kanji_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render kanji-unavailable", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// answer scores a reading against every reading of the kanji, and a
// picked or self-graded character against the kanji itself.
func (d kanjiDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	item, ok := d.Quiz.Find(r.PostFormValue("key"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	direction := domain.KanjiDirection(r.PostFormValue("direction")).Default()
	set := kanjiSetOf(r.PostFormValue("set"))
	picked := r.PostFormValue("picked")

	answer := item.Char
	accepted := []string{item.Char}
	isCorrect := picked == item.Char
	if direction == domain.KanjiRead {
		accepted = item.Readings()
		isCorrect = item.Accepts(picked)
		answer = picked
		if !isCorrect {
			if expected := r.PostFormValue("expected"); expected != "" && item.Accepts(expected) {
				answer = expected
			} else {
				answer = item.PrimaryReadings()[0]
			}
		}
	}

	if !d.RecordAnswer(w, r, userID, domain.ItemKanji, string(direction), item.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemKanji, string(direction), item.ItemKey(), answer)
	}

	nextHref := kanjiNextHref(direction, set)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	info := kanjiInfoOf(item)
	speech := info.Speech
	if direction == domain.KanjiRead {
		speech = domain.KanjiReadingSound(answer)
	}
	if err := d.RenderAnswer(w, r, userID, "kanji_result", isCorrect, KanjiAnswerView{
		Direction: direction,
		Set:       set,
		Correct:   isCorrect,
		Picked:    picked,
		Answer:    answer,
		Accepted:  accepted,
		Kanji:     info,
		Examples:  d.Catalog().KanjiExamples(item.Char),
		Speech:    speech,
		Mandarin:  mandarinAfterMiss(item, isCorrect),
		NextHref:  nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render kanji result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// kanjiDrill is the kanji drill over the loaded catalog.
type kanjiDrill struct {
	webpart.Host
	webpart.QuizContent[practice.KanjiQuiz]
}

func newKanjiDrill(h webpart.Host, quiz *practice.KanjiQuiz) webpart.Drill {
	d := kanjiDrill{h, webpart.NewQuizContent("kanji", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:      domain.ItemKanji,
		Title:     "漢字",
		TitleEN:   "Kanji",
		Label:     d.label,
		Enabled:   d.Enabled,
		Available: d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemKanji, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(d.Known, nil) },
		Ask:     d.ask,
		RetryHref: func(key, direction string, _ bool) string {
			return kanjiNextHref(domain.KanjiDirection(direction).Default(), domain.SetAllWords) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			return kanjiNextHref(domain.KanjiDirection(r.PostFormValue("direction")).Default(), kanjiSetOf(r.PostFormValue("set")))
		},
	}
}

func (d kanjiDrill) ask(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.Enabled(w, r) {
		return
	}
	kq, ok, err := d.Quiz.Generate(domain.KanjiDirection(due.Direction), domain.SetAllWords, practice.Focus[domain.Kanji](due.ItemKey))
	if err != nil || !ok {
		slog.ErrorContext(r.Context(), "failed to build due quiz (kanji)", "item_key", due.ItemKey, "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := d.Render(w, r, "kanji_quiz", kanjiQuestionView(kq, nextHref, queue)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (kanji)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d kanjiDrill) label(key string) string {
	if d.Quiz != nil {
		if item, ok := d.Quiz.Find(key); ok {
			return item.Char + "（" + strings.Join(item.PrimaryReadings(), "・") + "）"
		}
	}
	return key
}
