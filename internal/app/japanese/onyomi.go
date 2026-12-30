package japanese

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type onyomiParts struct {
	webpart.Host
	guesses domain.OnyomiGuessStore
}

type OnyomiQuizView struct {
	Direction    string
	ItemKey      string
	Prompt       string
	Answer       string
	Options      []string
	Onyomi       onyomiPrompt
	NextHref     string
	FromDueQueue bool
}

type onyomiPrompt struct {
	Traditional string `json:",omitempty"`
	Zhuyin      string
	Pinyin      string
	Taiwanese   string `json:",omitempty"`
	Untaught    bool
}

type OnyomiAnswerView struct {
	Correct  bool
	Picked   string
	Answer   string
	Speech   string
	Onyomi   onyomiResult
	NextHref string
}

type onyomiResult struct {
	Rule        onyomiRuleView
	Untaught    bool
	Exception   bool
	FitsRule    bool
	Others      []string
	Word        string
	WordReading string
	Tally       *domain.OnyomiTally `json:",omitempty"`
}

type onyomiRuleView struct {
	ID    string
	From  string
	To    string
	Text  string
	Holds int
	Total int
}

func onyomiRuleOf(r *http.Request, rule domain.OnyomiRule) onyomiRuleView {
	total := len(rule.Kanji())
	return onyomiRuleView{
		ID:    rule.ID,
		From:  webpart.LocaleText(r, rule.FromEN, rule.From),
		To:    webpart.LocaleText(r, rule.ToEN, rule.To),
		Text:  webpart.LocaleText(r, rule.TextEN, rule.Text),
		Holds: total - len(rule.Exceptions()),
		Total: total,
	}
}

const onyomiNextHref = "/ui/quiz?kind=onyomi"

func (d onyomiParts) drill() webpart.Drill {
	keys := jpquiz.OnyomiRuleKeys()
	return webpart.Drill{
		Kind:      domain.ItemOnyomi,
		Title:     "音讀推導",
		TitleEN:   "On'yomi by Sound",
		Label:     func(key string) string { return onyomiLabel(key, onyomiSoundsZH) },
		LabelEN:   func(key string) string { return onyomiLabel(key, onyomiSoundsEN) },
		Enabled:   func(http.ResponseWriter, *http.Request) bool { return true },
		Available: func() bool { return true },
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemOnyomi, keys), true
		},
		Quiz:    d.serveQuestion,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(webpart.KeySet(keys), nil) },
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			d.ask(w, r, userID, drill.Focus[domain.OnyomiRule](due.ItemKey), nextHref, queue)
		},
		RetryHref: func(key, _ string, _ bool) string { return onyomiNextHref + "&focus=" + url.QueryEscape(key) },
		AgainHref: func(*http.Request) string { return onyomiNextHref },
	}
}

func onyomiLabel(key string, sounds func(domain.OnyomiRule) (from, to string)) string {
	rule, ok := domain.OnyomiRuleByID(key)
	if !ok {
		return key
	}
	from, to := sounds(rule)
	return from + " → " + to
}

func onyomiSoundsZH(r domain.OnyomiRule) (from, to string) { return r.From, r.To }
func onyomiSoundsEN(r domain.OnyomiRule) (from, to string) { return r.FromEN, r.ToEN }

func (d onyomiParts) serveQuestion(w http.ResponseWriter, r *http.Request, userID int64) {
	pick := jpquiz.OnyomiPicker(r.Context(), d.Scheduler(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = drill.Focus[domain.OnyomiRule](focus)
	}
	d.ask(w, r, userID, pick, onyomiNextHref, false)
}

func (d onyomiParts) ask(w http.ResponseWriter, r *http.Request, userID int64, pick drill.PickFunc[domain.OnyomiRule], nextHref string, queue bool) {
	q, ok, err := jpquiz.GenerateOnyomi(pick, d.met(r.Context(), userID))
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}
	view := OnyomiQuizView{
		Direction: domain.OnyomiGuessDirection,
		ItemKey:   q.Rule.ItemKey(),
		Prompt:    q.Kanji.Char,
		Answer:    q.Kanji.On[0],
		Options:   q.Options,
		Onyomi: onyomiPrompt{
			Traditional: q.Kanji.Traditional,
			Zhuyin:      domain.Zhuyin(q.Kanji.Pinyin),
			Pinyin:      q.Kanji.Pinyin,
			Untaught:    d.untaught(r.Context(), userID, q.Rule),
		},
		NextHref:     nextHref,
		FromDueQueue: queue,
	}
	if q.Rule.ByTaiwanese {
		view.Onyomi.Taiwanese = q.Kanji.Taiwanese
	}
	if err := d.Render(w, r, "onyomi_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render on'yomi quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d onyomiParts) untaught(ctx context.Context, userID int64, rule domain.OnyomiRule) bool {
	return d.Scheduler().NeverAnswered(ctx, userID, domain.ItemOnyomi, rule.ItemKey())
}

func (d onyomiParts) met(ctx context.Context, userID int64) map[string]bool {
	studied, err := jpquiz.StudiedKanji(ctx, d.Scheduler(), userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load studied kanji", "error", err)
		studied = make(map[string]bool)
	}
	for _, g := range d.guessed(ctx, userID) {
		studied[g.Char] = true
	}
	return studied
}

func (d onyomiParts) guessed(ctx context.Context, userID int64) []domain.OnyomiGuess {
	if d.guesses == nil {
		return nil
	}
	guesses, err := d.guesses.OnyomiGuesses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load on'yomi guesses", "error", err)
	}
	return guesses
}

func (d onyomiParts) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	rule, ok := domain.OnyomiRuleByID(r.PostFormValue("key"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	kanji, ok := rule.KanjiOf(r.PostFormValue("char"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown kanji")
		return
	}
	picked := r.PostFormValue("picked")
	correct := slices.Contains(kanji.On, picked)
	fits := picked != "" && rule.Agrees(kanji, picked)
	untaught := d.untaught(r.Context(), userID, rule)

	d.keepGuess(r, userID, domain.OnyomiGuess{Char: kanji.Char, Rule: rule.ID, Taught: !untaught, Correct: correct, At: time.Now()})
	if !d.RecordAnswer(w, r, userID, domain.ItemOnyomi, domain.OnyomiGuessDirection, rule.ItemKey(), correct || fits, study.InputChoice) {
		return
	}

	view := OnyomiAnswerView{
		Correct: correct,
		Picked:  picked,
		Answer:  kanji.On[0],
		Speech:  domain.KanjiReadingSound(kanji.On[0]),
		Onyomi: onyomiResult{
			Rule:        onyomiRuleOf(r, rule),
			Untaught:    untaught,
			Exception:   !rule.Follows(kanji),
			FitsRule:    fits,
			Others:      kanji.On[1:],
			Word:        kanji.Word,
			WordReading: kanji.WordReading,
		},
		NextHref: onyomiNextHref,
	}
	if fromDueQueue {
		view.NextHref = webpart.DueNextHref()
	}
	if d.guesses != nil {
		tally := domain.TallyOnyomiGuesses(d.guessed(r.Context(), userID))
		view.Onyomi.Tally = &tally
	}
	if err := d.Render(w, r, "onyomi_result", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render on'yomi result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d onyomiParts) keepGuess(r *http.Request, userID int64, g domain.OnyomiGuess) {
	if d.guesses == nil {
		return
	}
	studied, err := jpquiz.StudiedKanji(r.Context(), d.Scheduler(), userID)
	if err == nil && !studied[g.Char] {
		err = d.guesses.SaveOnyomiGuess(r.Context(), userID, g)
	}
	if err != nil {
		slog.WarnContext(r.Context(), "failed to keep an on'yomi guess", "error", err)
	}
}

type OnyomiRulesView struct {
	Rules []onyomiRuleItem
	Tally domain.OnyomiTally
}

type onyomiRuleItem struct {
	onyomiRuleView
	Started    bool
	Learned    bool
	Examples   []onyomiExample
	Exceptions []onyomiExample
	Tally      domain.OnyomiTally
}

type onyomiExample struct {
	Char      string
	Zhuyin    string
	Pinyin    string
	Reading   string
	Taiwanese string `json:",omitempty"`
}

const onyomiExamples = 6

func (d onyomiParts) page() webpart.Page {
	return webpart.Page{Name: "onyomi", Get: d.servePage}
}

func (d onyomiParts) servePage(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	started, err := d.Scheduler().RetrievabilityFor(ctx, userID, domain.ItemOnyomi, time.Now())
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to load the on'yomi rules", err)
		return
	}
	learned, err := d.Scheduler().LearnedKeys(ctx, userID, domain.ItemOnyomi)
	if err != nil {
		slog.WarnContext(ctx, "failed to load learned on'yomi rules", "error", err)
	}
	guesses := d.guessed(ctx, userID)
	v := OnyomiRulesView{Tally: domain.TallyOnyomiGuesses(guesses)}
	for _, rule := range domain.OnyomiRules {
		item := onyomiRuleItem{onyomiRuleView: onyomiRuleOf(r, rule)}
		_, item.Started = started[rule.ItemKey()]
		_, item.Learned = learned[rule.ItemKey()]
		if item.Started {
			d.fillRule(&item, rule, guesses)
		} else {
			item.To, item.Text = "", ""
		}
		v.Rules = append(v.Rules, item)
	}
	if err := d.Render(w, r, "onyomi_rules", v); err != nil {
		slog.ErrorContext(ctx, "failed to render the on'yomi rules", "error", err)
	}
}

func (d onyomiParts) fillRule(item *onyomiRuleItem, rule domain.OnyomiRule, guesses []domain.OnyomiGuess) {
	for _, k := range rule.Kanji() {
		example := onyomiExample{Char: k.Char, Zhuyin: domain.Zhuyin(k.Pinyin), Pinyin: k.Pinyin, Reading: k.On[0]}
		if rule.ByTaiwanese {
			example.Taiwanese = k.Taiwanese
		}
		if !rule.Follows(k) {
			item.Exceptions = append(item.Exceptions, example)
		} else if len(item.Examples) < onyomiExamples {
			item.Examples = append(item.Examples, example)
		}
	}
	item.Tally = domain.TallyOnyomiGuesses(slices.DeleteFunc(slices.Clone(guesses), func(g domain.OnyomiGuess) bool { return g.Rule != rule.ID }))
}
