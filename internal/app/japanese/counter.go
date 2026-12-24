package japanese

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// CounterQuizView is one numbers-and-counters question: the written form and four readings.
type CounterQuizView struct {
	Group   domain.CounterGroup
	Prompt  string
	Answer  string
	Options []string
	// Accepted lists every reading scored correct; the first is the taught one.
	Accepted []string
	ItemKey  string
	// Counter names the counter word ("本") or "" for plain numbers.
	Counter string
	// Meaning says what the counter counts, shown under the prompt.
	Meaning  string
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

type CounterAnswerView struct {
	Group    domain.CounterGroup
	Correct  bool
	Picked   string
	Prompt   string
	Answer   string
	Accepted []string
	Counter  string
	Meaning  string
	Audio    string
	NextHref string
}

func counterGroupOf(v string) domain.CounterGroup {
	group := domain.CounterGroup(v)
	if !group.Valid() {
		return domain.CounterAllGroups
	}
	return group
}

func counterNextHref(group domain.CounterGroup) string {
	return "/ui/quiz?kind=counter&group=" + url.QueryEscape(string(group))
}

func counterQuestionView(q practice.CounterQuestion, group domain.CounterGroup, nextHref string, fromDueQueue bool) CounterQuizView {
	return CounterQuizView{
		Group:        group,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		Accepted:     q.Item.Readings,
		ItemKey:      q.Item.ItemKey(),
		Counter:      q.Item.Counter,
		Meaning:      q.Item.Meaning,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
}

func (d counterDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	group := counterGroupOf(r.URL.Query().Get("group"))
	pick := d.Scheduler().CounterPicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		// A retry link names its item; widen to every group so it is always found.
		group = domain.CounterAllGroups
		pick = practice.Focus[domain.CounterItem](focus)
	}
	q, ok, err := practice.GenerateCounter(group, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}
	if err := d.Render(w, r, "counter_quiz", counterQuestionView(q, group, counterNextHref(group), false)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render counter quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// answer scores the picked reading against every reading of the item the form names.
func (d counterDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	item, ok := domain.CounterByKey(r.PostFormValue("key"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	group := counterGroupOf(r.PostFormValue("group"))
	picked := r.PostFormValue("picked")
	isCorrect := item.Accepts(webpart.NormalizeAnswer(picked))

	if !d.RecordAnswer(w, r, userID, domain.ItemCounter, domain.CounterRead, item.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemCounter, domain.CounterRead, item.ItemKey(), item.Readings[0])
	}

	nextHref := counterNextHref(group)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	if err := d.RenderAnswer(w, r, userID, "counter_result", isCorrect, CounterAnswerView{
		Group:    group,
		Correct:  isCorrect,
		Picked:   picked,
		Prompt:   item.Written,
		Answer:   item.Readings[0],
		Accepted: item.Readings,
		Counter:  item.Counter,
		Meaning:  item.Meaning,
		Audio:    d.Catalog().CounterAudio(item.Written),
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render counter result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// counterDrill is the numbers and counters drill, built from a static table.
type counterDrill struct {
	webpart.Host
}

func newCounterDrill(h webpart.Host) webpart.Drill {
	d := counterDrill{h}
	return webpart.Drill{
		Kind:    domain.ItemCounter,
		Title:   "數字量詞",
		TitleEN: "Numbers & Counters",
		Label:   counterLabel,
		// Built from a static table, so always available.
		Enabled:   func(http.ResponseWriter, *http.Request) bool { return true },
		Available: func() bool { return true },
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemCounter, practice.CounterPoolKeys(domain.CounterAllGroups)), true
		},
		Quiz:   d.serve,
		Answer: d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc {
			return func(due practice.DueItem) (bool, error) {
				_, ok := domain.CounterByKey(due.ItemKey)
				return ok, nil
			}
		},
		Ask: d.ask,
		RetryHref: func(key, _ string, _ bool) string {
			return counterNextHref(domain.CounterAllGroups) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			return counterNextHref(counterGroupOf(r.PostFormValue("group")))
		},
	}
}

func (d counterDrill) ask(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	cq, ok, err := practice.GenerateCounter(domain.CounterAllGroups, practice.Focus[domain.CounterItem](due.ItemKey))
	if err != nil || !ok {
		slog.ErrorContext(r.Context(), "failed to build due quiz (counter)", "item_key", due.ItemKey, "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := d.Render(w, r, "counter_quiz", counterQuestionView(cq, domain.CounterAllGroups, nextHref, queue)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (counter)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func counterLabel(key string) string {
	if item, ok := domain.CounterByKey(key); ok {
		return item.Written + "（" + item.Readings[0] + "）"
	}
	return key
}
