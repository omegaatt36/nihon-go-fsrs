package webapp

import (
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func passCheck(t *testing.T, h *Handler, courseID int64, lesson int, at time.Time) {
	t.Helper()
	if _, err := h.lessonChecks.SaveLessonCheck(t.Context(), 0, learner.LessonCheck{CourseID: courseID, Lesson: lesson, Correct: 9, Total: 10}, at); err != nil {
		t.Fatal(err)
	}
}

type reviewQuestion struct {
	question
	ItemKey  string
	First    bool
	Sentence struct{ Key, Prefix, Suffix, Translation string }
}

func (q reviewQuestion) item(view string) roundItem {
	switch view {
	case "lesson_word_quiz":
		return roundItem{domain.ItemLessonWord, q.ItemKey}
	case "sentence_quiz":
		return roundItem{domain.ItemSentence, q.ItemKey}
	case "grammar_quiz":
		return roundItem{domain.ItemGrammar, q.ItemKey}
	default:
		return roundItem{domain.ItemVocab, q.Word.ItemKey()}
	}
}

func askDue(t *testing.T, h *Handler, query string) (roundItem, reviewQuestion, bool) {
	t.Helper()
	got := decodeEnvelope[reviewQuestion](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due"+query, nil))
	if got.View == "due_unavailable" {
		return roundItem{}, reviewQuestion{}, false
	}
	return got.Data.item(got.View), got.Data, true
}

func answerDue(t *testing.T, h *Handler, item roundItem, q reviewQuestion, right bool) {
	t.Helper()
	picked := "no such answer"
	if right {
		picked = q.Answer
	}
	form := url.Values{
		"kind": {string(item.kind)}, "key": {item.key}, "direction": {q.Direction}, "set": {"all"}, "picked": {picked}, "due": {"1"},
		"prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}, "zh": {q.Sentence.Translation},
	}
	if got := decodeEnvelope[struct{ Correct bool }](t, serve(t, h.handleAnswer, "/ui/answer", form)); got.Data.Correct != right {
		t.Fatalf("%v: correct = %v, want %v", item, got.Data.Correct, right)
	}
}

func passedItemCount(t *testing.T, h *Handler, lessons ...int) int {
	t.Helper()
	courses, err := h.loadCourses(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var passed []passedLesson
	for _, n := range lessons {
		passed = append(passed, passedLesson{course: courses[0], number: n})
	}
	total := 0
	for _, p := range h.itemsOf(passed) {
		total += len(p.keys)
	}
	return total
}

func onlyCard(t *testing.T, store *sqlite.Store, item roundItem) study.Progress {
	t.Helper()
	cards, err := store.ItemProgress(t.Context(), 0, item.kind, item.key)
	if err != nil || len(cards) != 1 {
		t.Fatalf("%v: cards = %v, err %v; want one", item, cards, err)
	}
	return cards[0]
}

func TestAMissedUntestedItemStartsAsNew(t *testing.T) {
	h, _, imported := newEnglishLessons(t)
	passCheck(t, h, imported.ID, 1, time.Now().Add(-time.Hour))
	item, q, ok := askDue(t, h, "")
	if !ok {
		t.Fatal("nothing to review after the check")
	}
	answerDue(t, h, item, q, false)
	card := onlyCard(t, h.ownWords.Store.(*sqlite.Store), item)
	if gap := time.Until(card.DueAt); card.State != fsrs.Learning || gap > time.Hour {
		t.Errorf("%v: state %v, back in %v; want the first learning step", item, card.State, gap)
	}
}

func TestUntestedItemsJoinTheDueReview(t *testing.T) {
	japanese := func(t *testing.T) (*Handler, int64) {
		h, _ := newTestHandlerWithStore(t)
		id, err := strconv.ParseInt(importSampleCourse(t, h), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return h, id
	}
	english := func(t *testing.T) (*Handler, int64) {
		h, _, imported := newEnglishLessons(t)
		return h, imported.ID
	}
	tests := []struct {
		name  string
		app   func(*testing.T) (*Handler, int64)
		kinds []study.ItemKind
	}{
		{"Japanese", japanese, []study.ItemKind{domain.ItemVocab, domain.ItemGrammar, domain.ItemSentence}},
		{"English", english, []study.ItemKind{domain.ItemLessonWord, domain.ItemSentence}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, id := tt.app(t)
			store := h.ownWords.Store.(*sqlite.Store)
			h, mcpServer, secret := newMCPTestHandlerOver(t, h, store, nil)
			wantDueFigures(t, h, mcpServer, secret, "before the check", 0)
			for lesson := 1; lesson <= 2; lesson++ {
				passCheck(t, h, id, lesson, time.Now().AddDate(0, 0, -3))
			}
			total := passedItemCount(t, h, 1, 2)
			if total <= learner.UntestedPerDay {
				t.Fatalf("the lessons have %d items, too few to reach the limit", total)
			}
			wantDueFigures(t, h, mcpServer, secret, "after the check", learner.UntestedPerDay)

			asked := map[study.ItemKind]int{}
			for n := range learner.UntestedPerDay {
				item, q, ok := askDue(t, h, "")
				if !ok {
					t.Fatalf("the review ended after %d items", n)
				}
				if q.First || !q.FromDueQueue {
					t.Errorf("%v: shown first = %v, in the review = %v; want it asked directly", item, q.First, q.FromDueQueue)
				}
				asked[item.kind]++
				answerDue(t, h, item, q, true)
				card := onlyCard(t, store, item)
				if gap := time.Until(card.DueAt); !card.InReview() || gap < 48*time.Hour {
					t.Errorf("%v: in review %v, back in %v; want a long first gap", item, card.InReview(), gap)
				}
				if n == 4 {
					wantDueFigures(t, h, mcpServer, secret, "halfway", learner.UntestedPerDay-5)
				}
			}
			for _, kind := range tt.kinds {
				if asked[kind] < 3 {
					t.Errorf("asked %v, want the kinds to take turns", asked)
				}
			}
			if item, _, ok := askDue(t, h, ""); ok {
				t.Errorf("the review went on with %v past the day's limit", item)
			}
			wantDueFigures(t, h, mcpServer, secret, "after the day's share", 0)
			if plan := getHome(t, h).Plan; plan.Introduced != 0 {
				t.Errorf("new items today = %d, want none of the daily limit used", plan.Introduced)
			}

			tomorrow, err := h.untestedItems(t.Context(), 0, time.Now().AddDate(0, 0, 1))
			if want := min(total-learner.UntestedPerDay, learner.UntestedPerDay); err != nil || len(tomorrow.forToday()) != want {
				t.Errorf("tomorrow = %d items, err %v; want %d", len(tomorrow.forToday()), err, want)
			}
		})
	}
}

func TestUntestedItemsLeaveOut(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id, err := strconv.ParseInt(importSampleCourse(t, h), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	store := h.ownWords.Store.(*sqlite.Store)
	now := time.Now()
	passCheck(t, h, id, 2, now.Add(-time.Hour))
	waiting := func() []roundItem {
		t.Helper()
		got, err := h.untestedItems(t.Context(), 0, now)
		if err != nil {
			t.Fatal(err)
		}
		return got.items
	}
	all := waiting()
	if len(all) != passedItemCount(t, h, 2) {
		t.Fatalf("waiting = %v, want everything in lesson 2", all)
	}

	known, met, reserved := roundItem{domain.ItemVocab, "本\tほん"}, roundItem{domain.ItemVocab, "雑誌\tざっし"}, roundItem{domain.ItemVocab, "辞書\tじしょ"}
	for _, item := range []roundItem{known, met, reserved} {
		if !slices.Contains(all, item) {
			t.Fatalf("waiting = %v, want %v before anything is known of it", all, item)
		}
	}
	if err := store.Mark(t.Context(), 0, known.key, domain.MarkKnown); err != nil {
		t.Fatal(err)
	}
	seedLearnedProgress(t, store, met.kind, string(domain.WordReadingMeaning), met.key)
	if ok, err := store.IntroduceItem(t.Context(), 0, reserved.kind, reserved.key, now.AddDate(0, 0, -1)); err != nil || !ok {
		t.Fatalf("introduce %v: %v, %v", reserved, ok, err)
	}
	if got := waiting(); slices.Contains(got, known) || slices.Contains(got, met) || !slices.Contains(got, reserved) {
		t.Errorf("waiting = %v, want no known or answered word, and the one only shown", got)
	}

	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 0, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	if got := waiting(); len(got) != 0 {
		t.Errorf("waiting = %v, want none while the daily limit is 0", got)
	}
	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 5, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteCourse(t.Context(), 0, id); err != nil {
		t.Fatal(err)
	}
	if got := waiting(); len(got) != 0 {
		t.Errorf("waiting = %v, want none of a deleted course", got)
	}
}

func TestUntestedItemsNeedEnoughOptions(t *testing.T) {
	h, _, _ := newEnglishLessons(t)
	store := h.ownWords.Store.(*sqlite.Store)
	id, err := store.SaveCourse(t.Context(), 0, course.Course{Title: "Short notes", CurrentLesson: 1, Lessons: []course.Lesson{{
		Number:   1,
		Entries:  []course.Entry{{Word: "ink", Meaning: "墨水"}, {Word: "pen", Meaning: "筆"}, {Word: "desk", Meaning: "書桌"}, {Word: "lamp", Meaning: "檯燈"}},
		Examples: []course.Example{{Target: "The pen is dry.", Meaning: "筆沒水了。"}, {Target: "The lamp is on.", Meaning: "檯燈亮著。"}},
	}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	passCheck(t, h, id, 1, time.Now())
	got, err := h.untestedItems(t.Context(), 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.items) != 4 || slices.ContainsFunc(got.items, func(i roundItem) bool { return i.kind != domain.ItemLessonWord }) {
		t.Errorf("waiting = %v, want the four words and no sentence from a book of two", got.items)
	}
}

func TestUntestedItemsCountTheDaysStarts(t *testing.T) {
	h, _, imported := newEnglishLessons(t)
	store := h.ownWords.Store.(*sqlite.Store)
	zone, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 5, Timezone: zone.String()}); err != nil {
		t.Fatal(err)
	}
	at := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, zone).UTC() }
	answer := func(when time.Time, kind study.ItemKind, direction, key string) {
		t.Helper()
		if err := h.scheduler.RecordAnswer(t.Context(), 0, kind, direction, key, true, study.InputChoice, when); err != nil {
			t.Fatal(err)
		}
	}
	room := func(when time.Time) int {
		t.Helper()
		got, err := h.untestedItems(t.Context(), 0, when)
		if err != nil {
			t.Fatal(err)
		}
		return learner.UntestedPerDay - got.today
	}

	answer(at(1, 12), domain.ItemLessonWord, domain.LessonWordRecall, "street")
	answer(at(2, 1), domain.ItemSentence, domain.SentenceCompose, "I live near the market.")
	passCheck(t, h, imported.ID, 1, at(2, 2))
	passCheck(t, h, imported.ID, 2, at(2, 2))
	if got := room(at(2, 3)); got != 0 {
		t.Errorf("started = %d right after the check, want its own answers left out", got)
	}
	answer(at(2, 4), domain.ItemLessonWord, domain.LessonWordListening, "street")
	if got := room(at(2, 5)); got != 0 {
		t.Errorf("started = %d, want a second direction of a met word left out", got)
	}
	if ok, err := store.IntroduceItem(t.Context(), 0, domain.ItemLessonWord, "rain", at(2, 6)); err != nil || !ok {
		t.Fatalf("introduce: %v, %v", ok, err)
	}
	answer(at(2, 6), domain.ItemLessonWord, domain.LessonWordRecall, "rain")
	if got := room(at(2, 7)); got != 0 {
		t.Errorf("started = %d, want a word of the daily limit left out", got)
	}
	answer(at(2, 23), domain.ItemLessonWord, domain.LessonWordRecall, "wind")
	if got := room(at(2, 23)); got != 1 {
		t.Errorf("started = %d, want the one item asked in the review", got)
	}
	if got := room(at(3, 0)); got != 0 {
		t.Errorf("started = %d after the learner's midnight, want a new day", got)
	}
}

func TestUntestedItemsWaitBehindDueCards(t *testing.T) {
	h, _, imported := newEnglishLessons(t)
	store := h.ownWords.Store.(*sqlite.Store)
	passCheck(t, h, imported.ID, 1, time.Now().Add(-time.Hour))
	seedDueProgress(t, store, domain.ItemLessonWord, domain.LessonWordRecall, "snow")
	if item, _, _ := askDue(t, h, ""); item.key != "snow" {
		t.Errorf("first = %v, want the due card", item)
	}

	skipSnow := "&skip=" + url.QueryEscape(`["lesson_word","meaning_to_word","snow"]`)
	first, q, ok := askDue(t, h, skipSnow)
	if !ok || first.kind != domain.ItemLessonWord {
		t.Fatalf("second = %v, want a word of the passed lesson", first)
	}
	skipBoth := skipSnow + "&skip=" + url.QueryEscape(`["lesson_word","`+q.Direction+`",`+strconv.Quote(first.key)+`]`)
	if item, _, ok := askDue(t, h, skipBoth); !ok || item == first {
		t.Errorf("after a skip = %v, want another item", item)
	}
	if item, _, ok := askDue(t, h, "&only=sentence"); !ok || item.kind != domain.ItemSentence {
		t.Errorf("sentences only = %v, want a sentence", item)
	}
}

func TestAPassedLessonLeavesThePlan(t *testing.T) {
	h, record, imported := newEnglishLessons(t)
	required := func() []string {
		var kinds []string
		for _, step := range courseTrackOf(t, h).Today {
			if !step.Optional {
				kinds = append(kinds, step.Kind)
			}
		}
		return kinds
	}
	if got := required(); !slices.Equal(got, []string{"words", "sentences"}) {
		t.Fatalf("steps = %v, want words and sentences before the check", got)
	}
	passCheck(t, h, imported.ID, 1, time.Now())
	if got := required(); len(got) != 0 {
		t.Errorf("steps = %v, want what is left to come in the review", got)
	}

	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {strconv.FormatInt(imported.ID, 10)}, "lesson": {"2"}})
	for _, key := range []string{"rain", "wind", "cloud", "snow"} {
		record(key, fsrs.Review)
	}
	if step := todaysStep(t, h, "words"); step.Count != 4 || step.CatchUp != nil {
		t.Errorf("words step = %+v, want lesson 2 done and no return to a passed lesson", step)
	}
}

func TestForecastSpreadsUntestedItems(t *testing.T) {
	days := make([]study.ForecastDay, 4)
	days[0].DueCount, days[1].DueCount = 2, 1
	untestedItems{items: make([]roundItem, 17), today: 4}.addTo(days)
	want := []int{6, 11, 3, 0}
	for i, day := range days {
		if day.DueCount != want[i] {
			t.Errorf("day %d = %d, want %d", i, day.DueCount, want[i])
		}
	}
}
