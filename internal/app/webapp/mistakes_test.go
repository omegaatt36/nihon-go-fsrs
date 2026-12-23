package webapp

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestMistakesRoundOrder(t *testing.T) {
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	m := mistakes{
		corrections: []domain.Correction{{Target: "新しい文です。"}, {Target: "古い文です。"}},
		missed: map[study.ItemKind][]study.Progress{
			domain.ItemVocab: {
				{ItemKind: domain.ItemVocab, ItemKey: "猫\tねこ", Direction: "kanji_reading", Wrong: 2, LastSeen: now},
				{ItemKind: domain.ItemVocab, ItemKey: "犬\tいぬ", Wrong: 5, LastSeen: now},
				{ItemKind: domain.ItemVocab, ItemKey: "鳥\tとり", Wrong: 9, LastSeen: now},
			},
			domain.ItemKana: {
				{ItemKind: domain.ItemKana, ItemKey: "あ", Wrong: 2, LastSeen: now.Add(time.Hour)},
				{ItemKind: domain.ItemKana, ItemKey: "ん", Wrong: 1, LastSeen: now},
			},
			// A saved correction already missed in the sentence drill is asked once.
			domain.ItemSentence: {{ItemKind: domain.ItemSentence, ItemKey: "古い文です。", Wrong: 3, LastSeen: now}},
		},
	}
	resolves := func(d practice.DueItem) (bool, error) { return d.ItemKey != "ん", nil }
	marks := map[string]string{"鳥\tとり": domain.MarkKnown}

	items, err := m.round(resolves, marks)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, string(it.Kind)+":"+it.ItemKey+":"+it.Direction)
	}
	want := []string{
		"sentence:新しい文です。:",
		"vocab:犬\tいぬ:",
		"sentence:古い文です。:",
		"kana:あ:",
		"vocab:猫\tねこ:kanji_reading",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("round = %q\nwant    %q", got, want)
	}
}

func TestMistakesNotebookRoundAsksEachItemOnce(t *testing.T) {
	ctx := context.Background()
	h, store := newTestHandlerWithStore(t)
	decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testCheckCourseJSON}}))
	saved, err := store.SaveCorrection(ctx, 0, domain.Correction{Said: "田中さんは学生ます。", Target: "田中さんは学生です。", Meaning: "田中先生是學生。", Note: "名詞後面用です。", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	student, teacher := domain.Word{Kanji: "学生", Kana: "がくせい"}.ItemKey(), domain.Word{Kanji: "先生", Kana: "せんせい"}.ItemKey()
	past := time.Now().Add(-time.Hour)
	for _, key := range []string{student, teacher} {
		if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemVocab, string(domain.WordKanjiReading), key, false, study.InputChoice, past); err != nil {
			t.Fatal(err)
		}
	}
	// A missed word the learner then marked known stays out of the round.
	if err := store.Mark(ctx, 0, teacher, domain.MarkKnown); err != nil {
		t.Fatal(err)
	}

	page := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	if len(page.Corrections) != 1 || page.Corrections[0].ID != saved.ID || page.Corrections[0].Said != saved.Said {
		t.Fatalf("corrections = %+v, want the saved one", page.Corrections)
	}
	if !page.CanSaveCorrections || page.PracticeCount != 2 || !strings.Contains(page.PracticeHref, "kind=mistakes") {
		t.Fatalf("practice = %q (%d), want a round of the correction and the missed word", page.PracticeHref, page.PracticeCount)
	}

	href := "/ui/api" + strings.TrimPrefix(page.PracticeHref, "/ui")
	var asked []string
	for i := 0; ; i++ {
		got := decodeEnvelope[checkQuestion](t, serve(t, h.handleQuiz, href, nil))
		if got.View == "due_unavailable" {
			break
		}
		kind, ok := kindOfCheckView[got.View]
		if !ok || i >= page.PracticeCount {
			t.Fatalf("question %d is view %q, want one of %d notebook questions", i, got.View, page.PracticeCount)
		}
		key := got.Data.ItemKey
		if kind == domain.ItemVocab {
			key = got.Data.Word.ItemKey()
		}
		asked = append(asked, key)
		href = got.Data.NextHref
		if err := h.scheduler.RecordAnswer(ctx, 0, kind, "", key, true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{saved.Target, student}; strings.Join(asked, "|") != strings.Join(want, "|") {
		t.Errorf("asked %q, want %q", asked, want)
	}

	next, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	form := next.Query()
	form.Set("correct", "2")
	form.Set("total", "2")
	if again := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/summary", form)).Data.AgainHref; again != mistakesHref(time.Time{}) {
		t.Errorf("AgainHref = %q, want a new notebook round", again)
	}
}

func TestMistakesRoundStopsAtItsSize(t *testing.T) {
	ctx := context.Background()
	h, _ := newTestHandlerWithStore(t)
	past := time.Now().Add(-time.Hour)
	kana := []string{"あ", "い", "う", "え", "お", "か", "き", "く", "け", "こ", "さ", "し"}
	for _, k := range kana {
		if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemKana, "", k, false, study.InputChoice, past); err != nil {
			t.Fatal(err)
		}
	}
	since := time.Now().Add(-time.Minute)
	for _, k := range kana[:mistakesRoundSize] {
		if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemKana, "", k, true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := serve(t, h.handleQuiz, "/ui/api"+strings.TrimPrefix(mistakesHref(since), "/ui"), nil); !strings.Contains(got.Body.String(), "due_unavailable") {
		t.Errorf("after %d answers the round served %s, want it over", mistakesRoundSize, got.Body.String())
	}
}
