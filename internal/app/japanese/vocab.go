package japanese

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type VocabQuizView struct {
	Direction    domain.WordDirection
	Set          domain.WordSet
	Prompt       string
	Answer       string
	Options      []string
	Word         domain.Word
	Accepted     []string
	NextHref     string
	Affixes      domain.KanaAffixes
	StemOnly     bool
	PromptAudio  bool
	FromDueQueue bool
	First        bool
	Recall       bool
}

func promptAudioAllowed(d domain.WordDirection) bool {
	return d == domain.WordReadingMeaning || d.Listening()
}

func (d vocabDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
		return
	}
	mode := domain.WordDirection(r.URL.Query().Get("direction")).DefaultMode()
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() {
		set = domain.SetAllWords
	}
	input := webpart.InputMode(r.URL.Query().Get("input"))

	now := time.Now()
	focus := r.URL.Query().Get("focus")
	filter := jpquiz.VocabFilter(r.Context(), d.Scheduler(), userID)
	scope, scoped := webpart.ParseCourseScope(r.URL.Query())
	if scoped {
		courseFilter, found, err := d.CourseFilter(r.Context(), userID, scope, filter)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course for the vocab quiz", "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if !found {
			webpart.RenderError(w, r, http.StatusNotFound, "course not found")
			return
		}
		filter, set = courseFilter, domain.SetAllWords
	}
	poolSet := set
	var learnNext map[string]bool
	if focus == "" {
		learnNext = nextWords(r.Context(), d.Scheduler(), userID, now)
	}
	if len(learnNext) > 0 {
		poolSet, filter = domain.SetAllWords, addNextWords(set, filter, learnNext)
	}
	sources := []*practice.Scheduler{d.Scheduler()}
	if scope.Plan {
		sources = []*practice.Scheduler{d.Scheduler().From(study.BucketNew), d.Scheduler().From(study.BucketDue)}
	}
	quiz := d.learnerQuiz(r, userID)
	var wq jpquiz.WordQuestion
	var ok bool
	var err error
	for _, source := range sources {
		pickFor := func(direction domain.WordDirection) drill.PickFunc[domain.Word] {
			if focus != "" {
				return drill.Focus[domain.Word](focus)
			}
			return jpquiz.WordPicker(r.Context(), source, userID, direction, now)
		}
		if mode.ByShape() {
			wq, ok, err = quiz.GenerateByShape(mode, poolSet, filter, learnNext, pickFor)
		} else {
			wq, ok, err = quiz.GeneratePlanned(mode, poolSet, filter, pickFor(mode))
		}
		if ok || err != nil {
			break
		}
	}
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderNothingToAsk(w, r, userID, now, d.renderUnavailable)
		return
	}

	tmpl, recall := "vocab_quiz", false
	if input == webpart.InputType && vocabTypeSupported(wq.Direction) {
		tmpl = "type_vocab"
	} else if d.recallTyped(r.Context(), userID, wq.Direction, wq.Word.ItemKey()) {
		tmpl, recall = "type_vocab", true
	}
	if err := d.Render(w, r, tmpl, VocabQuizView{
		Direction:   wq.Direction,
		Set:         set,
		Prompt:      wq.Prompt,
		Answer:      wq.Answer,
		Options:     wq.Options,
		Word:        wq.Word,
		Accepted:    wq.Accepted,
		NextHref:    vocabNextHref(mode, set, input) + scope.Query(),
		Affixes:     wq.Affixes,
		StemOnly:    wq.StemOnly,
		PromptAudio: promptAudioAllowed(wq.Direction),
		First:       d.Scheduler().NeverAnswered(r.Context(), userID, domain.ItemVocab, wq.Word.ItemKey()),
		Recall:      recall,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render vocab quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func nextWords(ctx context.Context, scheduler *practice.Scheduler, userID int64, now time.Time) map[string]bool {
	next := map[string]bool{}
	for key, mark := range scheduler.MarksFor(ctx, userID) {
		if mark == domain.MarkNext {
			next[key] = true
		}
	}
	if len(next) == 0 {
		return nil
	}
	answered, err := scheduler.RetrievabilityFor(ctx, userID, domain.ItemVocab, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load answered words; asking without the words to learn next", "error", err)
		return nil
	}
	maps.DeleteFunc(next, func(key string, _ bool) bool {
		_, ok := answered[key]
		return ok
	})
	plan, _, err := scheduler.DailyPlan(ctx, userID, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load the daily plan; asking without the words to learn next", "error", err)
		return nil
	}
	if !plan.Spent() {
		return next
	}
	introduced, err := scheduler.IntroducedKeys(ctx, userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(ctx, "failed to load introduced words; asking without the words to learn next", "error", err)
		return nil
	}
	maps.DeleteFunc(next, func(key string, _ bool) bool {
		_, ok := introduced[key]
		return !ok
	})
	return next
}

func addNextWords(set domain.WordSet, filter domain.WordFilter, next map[string]bool) domain.WordFilter {
	return func(pool []domain.Word) []domain.Word {
		kept := make([]domain.Word, 0, len(pool))
		var asked []domain.Word
		for _, w := range pool {
			switch {
			case next[w.ItemKey()]:
				asked = append(asked, w)
			case set.Matches(w.Level):
				kept = append(kept, w)
			}
		}
		if filter != nil {
			kept = filter(kept)
		}
		return append(kept, asked...)
	}
}

func (d vocabDrill) renderUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := d.Render(w, r, "vocab_unavailable", nil); err != nil {
		slog.Error("failed to render vocab-unavailable", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func vocabNextHref(mode domain.WordDirection, set domain.WordSet, input webpart.InputMode) string {
	s := "/ui/quiz?kind=vocab&direction=" + string(mode) + "&set=" + string(set)
	if input == webpart.InputType && (mode == domain.WordByShape || vocabTypeSupported(mode)) {
		s += "&input=type"
	}
	return s
}

type VocabAnswerView struct {
	Direction  domain.WordDirection
	Set        domain.WordSet
	Input      webpart.InputMode
	Correct    bool
	Picked     string
	Word       domain.Word
	AnswerRuby []domain.RubySegment
	NextHref   string
}

func (d vocabDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	input := webpart.InputMode(r.PostFormValue("input"))
	q, ok := d.learnerQuiz(r, userID).Answer(r.PostFormValue("key"), domain.WordDirection(r.PostFormValue("direction")), r.PostFormValue("stem") == "1")
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := scoreAccepted(picked, q.Accepted)

	if !d.RecordAnswer(w, r, userID, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), isCorrect, input.History()) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), q.Answer)
	}

	nextHref := vocabNextHref(q.Direction, set, input)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	if err := d.RenderAnswer(w, r, userID, "vocab_result", isCorrect, VocabAnswerView{
		Direction:  q.Direction,
		Set:        set,
		Input:      input,
		Correct:    isCorrect,
		Picked:     picked,
		Word:       q.Word,
		AnswerRuby: headwordRuby(q.Answer, q.Word),
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render vocab result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d vocabDrill) learnerQuiz(r *http.Request, userID int64) *jpquiz.WordQuiz {
	own, err := d.OwnWords(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load a learner's own words; asking without them", "error", err)
	}
	return d.Quiz.With(own).InEnglish(webpart.RequestLocale(r) == "en")
}

func vocabTypeSupported(d domain.WordDirection) bool {
	return d == domain.WordKanjiReading || d == domain.WordMeaningReading
}

func scoreAccepted(picked string, accepted []string) bool {
	normPicked := webpart.NormalizeAnswer(picked)
	for _, entry := range accepted {
		if webpart.NormalizeAnswer(entry) == normPicked {
			return true
		}
	}
	return false
}

type vocabDrill struct {
	webpart.Host
	webpart.QuizContent[jpquiz.WordQuiz]
}

func newVocabDrill(h webpart.Host, quiz *jpquiz.WordQuiz) webpart.Drill {
	d := vocabDrill{h, webpart.NewQuizContent("vocabulary", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:       domain.ItemVocab,
		Title:      "單字",
		TitleEN:    "Vocabulary",
		Typable:    func(direction string) bool { return vocabTypeSupported(domain.WordDirection(direction)) },
		Label:      wordKeyLabel,
		DetailHref: wordDetail(h),
		CheckAs:    d.checkAs,
		CourseKey:  domain.CourseEntryKey,
		Enabled:    d.Enabled,
		Available:  d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemVocab, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: d.askable,
		Ask:     d.ask,
		RetryHref: func(key, direction string, typed bool) string {
			href := "/ui/quiz?kind=vocab&direction=" + url.QueryEscape(string(domain.WordDirection(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
			if typed {
				href += "&input=type"
			}
			return href
		},
		AgainHref: func(r *http.Request) string {
			mode := domain.WordDirection(r.PostFormValue("direction")).DefaultMode()
			set := domain.WordSet(r.PostFormValue("set"))
			input := webpart.InputMode(r.PostFormValue("input"))
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return vocabNextHref(mode, set, input) + scope.Query()
		},
	}
}

func (d vocabDrill) checkAs(ctx context.Context, userID int64, key string) string {
	if w, ok := d.FindWord(ctx, userID, key); ok && w.HasKanji() && !w.IsFalseFriend() {
		return string(domain.WordKanjiReading)
	}
	return string(domain.WordReadingMeaning)
}

func (d vocabDrill) askable(ctx context.Context, userID int64) webpart.AskableFunc {
	var own map[string]struct{}
	return func(due practice.DueItem) (bool, error) {
		if _, ok := d.Known[due.ItemKey]; ok {
			return true, nil
		}
		if own == nil {
			words, err := d.OwnWords(ctx, userID)
			if err != nil {
				return false, err
			}
			own = make(map[string]struct{}, len(words))
			for _, w := range words {
				own[w.ItemKey()] = struct{}{}
			}
		}
		_, ok := own[due.ItemKey]
		return ok, nil
	}
}

func (d vocabDrill) ask(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.Enabled(w, r) {
		return
	}
	direction := domain.WordDirection(due.Direction).Default()
	wq, ok := d.learnerQuiz(r, userID).GenerateFiltered(direction, domain.SetAllWords, jpquiz.VocabFilter(r.Context(), d.Scheduler(), userID), drill.Focus[domain.Word](due.ItemKey))
	if !ok {
		d.RenderDueUnavailable(w, r)
		return
	}
	tmpl, recall := "vocab_quiz", false
	if d.AnswersTyped(r, userID, domain.ItemVocab, string(wq.Direction)) {
		tmpl = "type_vocab"
	} else if d.recallTyped(r.Context(), userID, wq.Direction, wq.Word.ItemKey()) {
		tmpl, recall = "type_vocab", true
	}
	if err := d.Render(w, r, tmpl, VocabQuizView{
		Direction:    wq.Direction,
		Set:          wq.Set,
		Prompt:       wq.Prompt,
		Answer:       wq.Answer,
		Options:      wq.Options,
		Word:         wq.Word,
		Accepted:     wq.Accepted,
		NextHref:     nextHref,
		Affixes:      wq.Affixes,
		StemOnly:     wq.StemOnly,
		PromptAudio:  promptAudioAllowed(wq.Direction),
		FromDueQueue: queue,
		Recall:       recall,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (vocab)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
