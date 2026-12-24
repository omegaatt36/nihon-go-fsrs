package webapp

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Mirrors how the frontend posts the summary: no server-side session exists,
// so every render starts from what the client hands over.
func postSummary(t *testing.T, h *Handler, fields ...string) summaryView {
	t.Helper()
	form, err := url.ParseQuery(strings.Join(fields, "&"))
	if err != nil {
		t.Fatalf("parse summary fields: %v", err)
	}
	got := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/summary", form))
	if got.View != "summary" {
		t.Fatalf("view = %q, want summary", got.View)
	}
	return got.Data
}

// pinnedItem follows a retry href through handleQuiz and returns the item the
// question pinned: the hiragana key for kana, the word key for word drills.
func pinnedItem(t *testing.T, h *Handler, href string) string {
	t.Helper()
	q := decodeEnvelope[struct {
		Hiragana string
		Word     domain.Word
	}](t, serve(t, h.handleQuiz, href, nil)).Data
	if q.Hiragana != "" {
		return q.Hiragana
	}
	return q.Word.ItemKey()
}

func TestSummaryEchoesTally(t *testing.T) {
	h := newTestHandler(t)
	got := postSummary(t, h, "correct=3", "total=5", "kind=kana", "mode=hiragana", "direction=forward", "set=seion")
	if got.Correct != 3 || got.Total != 5 || len(got.Missed) != 0 {
		t.Errorf("summary = %+v, want 3 of 5 with no misses", got)
	}
}

func TestSummaryMissedItemsAreRetryable(t *testing.T) {
	cases := []struct {
		name      string
		kind      string
		key       string
		direction string
	}{
		{"kana", "kana", "あ", "forward"},
		{"vocab", "vocab", "会う\tあう", "kanji_to_reading"},
		{"verb", "verb", "書く\tかく", "masu"},
		{"adjective", "adjective", "高い\tたかい", "past"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			got := postSummary(t, h, "correct=0", "total=1", "kind="+tc.kind, "mode=hiragana", "direction="+tc.direction,
				"miss_kind="+tc.kind, "miss_key="+url.QueryEscape(tc.key), "miss_direction="+tc.direction)
			if len(got.Missed) != 1 {
				t.Fatalf("missed = %+v, want one entry", got.Missed)
			}
			href := got.Missed[0].RetryHref
			if !strings.Contains(href, "focus=") {
				t.Errorf("retry href %q has no focus", href)
			}
			if item := pinnedItem(t, h, href); item != tc.key {
				t.Errorf("retry %s pinned %q, want the missed item %q", href, item, tc.key)
			}
		})
	}
}

// Deduping is the client's job; the server must still render one row when a
// duplicate miss entry slips through in the POST.
func TestSummaryDedupesRepeatedMisses(t *testing.T) {
	h := newTestHandler(t)
	got := postSummary(t, h, "correct=0", "total=2", "kind=kana", "mode=hiragana", "direction=forward", "set=seion",
		"miss_kind=kana", "miss_key=あ", "miss_direction=forward",
		"miss_kind=kana", "miss_key=あ", "miss_direction=forward")
	if len(got.Missed) != 1 {
		t.Errorf("missed = %+v, want one row for one item", got.Missed)
	}
}

// The client posts each miss as its own repeated miss_kind/miss_key/
// miss_direction triple; the server restores them entry by entry, each row
// retrying its own item through its own drill.
func TestSummaryRestoresRepeatedMissFieldsPerItem(t *testing.T) {
	cases := []struct {
		name       string
		missFields []string
		wantItems  []string
	}{
		{
			name: "misses of different kinds keep their parallel fields aligned",
			missFields: []string{
				"miss_kind=kana", "miss_key=あ", "miss_direction=forward",
				"miss_kind=vocab", "miss_key=" + url.QueryEscape("会う\tあう"), "miss_direction=kanji_to_reading",
			},
			wantItems: []string{"あ", "会う\tあう"},
		},
		{
			name: "three misses restore as three independent rows",
			missFields: []string{
				"miss_kind=kana", "miss_key=あ", "miss_direction=forward",
				"miss_kind=kana", "miss_key=い", "miss_direction=forward",
				"miss_kind=kana", "miss_key=う", "miss_direction=forward",
			},
			wantItems: []string{"あ", "い", "う"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			fields := append([]string{"correct=0", "total=" + strconv.Itoa(len(tc.wantItems)), "kind=kana", "mode=hiragana", "direction=forward", "set=seion"}, tc.missFields...)
			got := postSummary(t, h, fields...)
			if len(got.Missed) != len(tc.wantItems) {
				t.Fatalf("missed = %+v, want %d rows", got.Missed, len(tc.wantItems))
			}
			for i, entry := range got.Missed {
				if item := pinnedItem(t, h, entry.RetryHref); item != tc.wantItems[i] {
					t.Errorf("row %d (%s) pinned %q, want %q", i, entry.RetryHref, item, tc.wantItems[i])
				}
			}
		})
	}
}

func TestSummaryAgainHref(t *testing.T) {
	cases := []struct {
		name   string
		fields []string
		want   string
	}{
		{"kana", []string{"kind=kana", "mode=katakana", "direction=reverse", "set=yoon", "input=type"}, "/ui/quiz?mode=katakana&direction=reverse&set=yoon&input=type"},
		{"vocab", []string{"kind=vocab", "direction=meaning_to_reading", "set=n4"}, "/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n4"},
		{"vocab by shape", []string{"kind=vocab", "direction=by_shape", "set=n5", "input=type"}, "/ui/quiz?kind=vocab&direction=by_shape&set=n5&input=type"},
		{"verb", []string{"kind=verb", "form=te", "set=n5"}, "/ui/quiz?kind=verb&form=te&set=n5"},
		{"adjective", []string{"kind=adjective", "form=adverb", "set=n4"}, "/ui/quiz?kind=adjective&form=adverb&set=n4"},
		{"cloze", []string{"kind=cloze", "set=n4", "input=choice"}, "/ui/quiz?kind=cloze&set=n4"},
		{"typed cloze", []string{"kind=cloze", "set=n4", "input=type"}, "/ui/quiz?kind=cloze&set=n4&input=type"},
		// A finished mixed-queue session restarts into the queue.
		{"due queue", []string{"kind=due"}, "/ui/quiz?kind=due"},
		{"filtered due queue", []string{"kind=due", "only=vocab", "only=verb"}, "/ui/quiz?kind=due&only=vocab&only=verb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			got := postSummary(t, h, append([]string{"correct=1", "total=1"}, tc.fields...)...)
			if got.AgainHref != tc.want {
				t.Errorf("AgainHref = %q, want %q", got.AgainHref, tc.want)
			}
			if !strings.HasSuffix(tc.name, "due queue") {
				serve(t, h.handleQuiz, tc.want, nil)
			}
		})
	}
}

func TestSummaryMissedEntriesToleratesMismatchedArrays(t *testing.T) {
	h := newTestHandler(t)
	got := postSummary(t, h, "correct=0", "total=1", "kind=kana", "mode=hiragana", "direction=forward", "set=seion", "miss_key=あ")
	if len(got.Missed) != 1 || got.Missed[0].Label != "あ" {
		t.Fatalf("missed = %+v, want the あ entry kept", got.Missed)
	}
	if href := got.Missed[0].RetryHref; !strings.HasPrefix(href, "/ui/quiz?mode=hiragana") {
		t.Errorf("mismatched POST should degrade to a kana retry href, got %q", href)
	}
}

// Pins reuse of the same reviewLabel helpers reviewSection uses, over a second
// implementation that could drift.
func TestSummaryEntryViewLabelMatchesReview(t *testing.T) {
	h := newTestHandler(t)
	got := postSummary(t, h, "correct=0", "total=1", "kind=vocab", "direction=kanji_to_reading", "set=n5",
		"miss_kind=vocab", "miss_key="+url.QueryEscape("会う\tあう"), "miss_direction=kanji_to_reading")
	if want := h.reviewLabel(domain.ItemVocab, "会う\tあう"); len(got.Missed) != 1 || got.Missed[0].Label != want {
		t.Errorf("missed = %+v, want label %q", got.Missed, want)
	}
}

func TestSummaryAgainHrefCourseDrills(t *testing.T) {
	h := newTestHandlerWithDB(t)
	cases := []struct {
		name   string
		fields []string
		want   string
	}{
		{"sentence unscoped", []string{"kind=sentence"}, "/ui/quiz?kind=sentence"},
		{"sentence with listening", []string{"kind=sentence", "direction=mixed"}, "/ui/quiz?kind=sentence&direction=mixed"},
		{"sentence scoped", []string{"kind=sentence", "course=3", "lesson=2", "scope=only"}, "/ui/quiz?kind=sentence&course=3&lesson=2&scope=only"},
		{"grammar scoped", []string{"kind=grammar", "course=3", "lesson=2", "scope=only"}, "/ui/quiz?kind=grammar&course=3&lesson=2&scope=only"},
		{"order scoped", []string{"kind=order", "course=3", "lesson=2"}, "/ui/quiz?kind=order&course=3&lesson=2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := postSummary(t, h, append([]string{"correct=1", "total=1"}, tc.fields...)...)
			if got.AgainHref != tc.want {
				t.Errorf("AgainHref = %q, want %q", got.AgainHref, tc.want)
			}
		})
	}
}
