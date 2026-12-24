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

// ClozeQuizView is the cloze quiz question.
type ClozeQuizView struct {
	Set      domain.WordSet
	Input    webpart.InputMode
	Prompt   string
	Answer   string
	Options  []string
	Sentence domain.ClozeSentence
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

func (d clozeDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.URL.Query().Get("set"))
	input := webpart.InputMode(r.URL.Query().Get("input"))

	pick := d.Scheduler().ClozePicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = practice.Focus[domain.ClozeSentence](focus)
	}
	q, ok, err := d.Quiz.GeneratePlanned(set, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}

	if err := d.Render(w, r, "cloze_quiz", ClozeQuizView{
		Set:      q.Set,
		Input:    input,
		Prompt:   q.Prompt,
		Answer:   q.Answer,
		Options:  q.Options,
		Sentence: q.Sentence,
		Word:     q.Word,
		Accepted: q.Accepted,
		NextHref: clozeNextHref(q.Set, input),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render cloze quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func clozeNextHref(set domain.WordSet, inputs ...webpart.InputMode) string {
	href := "/ui/quiz?kind=cloze&set=" + string(set)
	if len(inputs) > 0 && inputs[0] == webpart.InputType {
		href += "&input=type"
	}
	return href
}

type ClozeAnswerView struct {
	Set      domain.WordSet
	Correct  bool
	Picked   string
	Answer   string
	Sentence domain.ClozeSentence
	Word     domain.Word
	// AnswerRuby is the blanked headword split with its reading when the
	// blank was written in kanji.
	AnswerRuby []domain.RubySegment
	Audio      string
	Speech     string
	NextHref   string
}

// answer scores the picked or typed answer against the catalog sentence the form names.
func (d clozeDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	input := webpart.InputMode(r.PostFormValue("input"))
	q, ok := d.Quiz.Answer(r.PostFormValue("key"), r.PostFormValue("prefix"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := scoreAccepted(picked, q.Accepted)

	if !d.RecordAnswer(w, r, userID, domain.ItemCloze, domain.ClozeFill, q.Sentence.ItemKey(), isCorrect, input.History()) {
		return
	}

	nextHref := clozeNextHref(set, input)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	full := q.Sentence.Full()
	if err := d.RenderAnswer(w, r, userID, "cloze_result", isCorrect, ClozeAnswerView{
		Set:        set,
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     q.Answer,
		Sentence:   q.Sentence,
		Word:       q.Word,
		AnswerRuby: headwordRuby(q.Answer, q.Word),
		Audio:      d.Catalog().ExampleAudio(full),
		Speech:     full,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render cloze result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// clozeDrill is the cloze drill over the loaded catalog.
type clozeDrill struct {
	webpart.Host
	webpart.QuizContent[practice.ClozeQuiz]
}

func newClozeDrill(h webpart.Host, quiz *practice.ClozeQuiz) webpart.Drill {
	d := clozeDrill{h, webpart.NewQuizContent("cloze", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:      domain.ItemCloze,
		Title:     "例句",
		TitleEN:   "Cloze",
		Typable:   func(string) bool { return true },
		Label:     wordKeyLabel,
		Enabled:   d.Enabled,
		Available: d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemCloze, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(d.Known, nil) },
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			if !d.Enabled(w, r) {
				return
			}
			cq := d.Quiz.Generate(domain.SetAllWords, practice.Focus[domain.ClozeSentence](due.ItemKey))
			input := webpart.InputChoice
			if d.AnswersTyped(r, userID, domain.ItemCloze, due.Direction) {
				input = webpart.InputType
			}
			if err := d.Render(w, r, "cloze_quiz", ClozeQuizView{
				Set:          cq.Set,
				Input:        input,
				Prompt:       cq.Prompt,
				Answer:       cq.Answer,
				Options:      cq.Options,
				Sentence:     cq.Sentence,
				Word:         cq.Word,
				Accepted:     cq.Accepted,
				NextHref:     nextHref,
				FromDueQueue: queue,
			}); err != nil {
				slog.ErrorContext(r.Context(), "failed to render due quiz (cloze)", "error", err)
				webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			}
		},
		RetryHref: func(key, _ string, typed bool) string {
			href := "/ui/quiz?kind=cloze&set=all&focus=" + url.QueryEscape(key)
			if typed {
				href += "&input=type"
			}
			return href
		},
		AgainHref: func(r *http.Request) string {
			set := domain.WordSet(r.PostFormValue("set"))
			if !set.Valid() {
				set = domain.SetAllWords
			}
			return clozeNextHref(set, webpart.InputMode(r.PostFormValue("input")))
		},
	}
}
