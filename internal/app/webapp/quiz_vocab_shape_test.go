package webapp

import (
	"maps"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestVocabByShapeAsksEachWordItsOwnWay(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	seen := map[domain.WordDirection]bool{}
	for range 40 {
		q := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=by_shape&set=n5&input=type", nil)).Data
		seen[q.Direction] = true
		switch q.Direction {
		case domain.WordKanjiReading:
			if !q.Word.HasKanji() {
				t.Fatalf("kana-only %q asked for its reading", q.Word.Kana)
			}
		case domain.WordReadingMeaning:
			// A false friend is asked its meaning as well as its reading.
			if q.Word.HasKanji() && !q.Word.IsFalseFriend() {
				t.Fatalf("%q asked for its meaning, want its reading", q.Word.Kanji)
			}
		default:
			t.Fatalf("direction = %s", q.Direction)
		}
		if !strings.Contains(q.NextHref, "direction=by_shape") || !strings.Contains(q.NextHref, "input=type") {
			t.Fatalf("NextHref = %q, want the mode and typed input kept", q.NextHref)
		}
	}
	if !seen[domain.WordKanjiReading] {
		t.Errorf("directions = %v, want kanji words asked for their reading", seen)
	}
}

// Kanji → reading is the drill's default. Without its kana-only words a lesson
// could never be finished in it.
func TestKanjiToReadingTeachesALessonsKanaOnlyWords(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	const book = `{"book": "課本", "lessons": [{"lesson": 1, "title": "一", "words": [
		{"ja": "水", "kana": "みず", "zh": "水"},
		{"ja": "本", "kana": "ほん", "zh": "書"},
		{"ja": "テレビ", "kana": "テレビ", "zh": "電視"}]}]}`
	c := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {book}})).Data
	round := "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=all&lesson=1&scope=only&course=" + strconv.FormatInt(c.ID, 10)

	asked := map[string]domain.WordDirection{}
	for range 200 {
		if len(asked) == 3 {
			break
		}
		q := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, round, nil)).Data
		if !strings.Contains(q.NextHref, "direction=kanji_to_reading") {
			t.Fatalf("NextHref = %q, want the mode kept", q.NextHref)
		}
		asked[q.Word.Kana] = q.Direction
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]domain.WordDirection{"みず": domain.WordKanjiReading, "ほん": domain.WordKanjiReading, "テレビ": domain.WordReadingMeaning}
	if !maps.Equal(asked, want) {
		t.Errorf("asked = %v, want %v", asked, want)
	}
}
