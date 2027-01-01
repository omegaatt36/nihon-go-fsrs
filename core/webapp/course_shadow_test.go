package webapp

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func getShadow(t *testing.T, h *Handler) shadowView {
	t.Helper()
	got := decodeEnvelope[shadowView](t, serve(t, h.signedIn(h.handleShadow), "/ui/api/shadow", nil))
	if got.View != "shadow" {
		t.Fatalf("view = %q, want shadow", got.View)
	}
	return got.Data
}

func shadowRating(sentence, rating, attempt string) url.Values {
	return url.Values{"sentence": {sentence}, "rating": {rating}, "attempt": {attempt}}
}

func TestShadowingRepeatsCourseSentences(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindSentence)
	if rec := serveStatus(h.serveFrontend, "/ui/shadow", nil); rec.Code != http.StatusOK {
		t.Errorf("opening the page from its address: status %d", rec.Code)
	}
	if day := getHome(t, h).Day; day == nil || day.Article != "" {
		t.Fatalf("day without a course = %+v, want nothing to shadow", day)
	}
	importEnglishCourse(t, h)
	day := getHome(t, h).Day
	if day == nil || day.Article == "" || day.ShadowHref != "/ui/shadow" || len(day.Sentences) != drill.ShadowGoal {
		t.Fatalf("day = %+v, want three sentences of the lesson on the shadowing page", day)
	}

	view := getShadow(t, h)
	if view.Title != day.Title || len(view.Sentences) != drill.ShadowGoal {
		t.Fatalf("shadowing = %+v, want the three sentences of the day", view)
	}
	for i, s := range view.Sentences {
		if s.Text == "" || s.Meaning == "" {
			t.Errorf("sentence = %+v, want a text and its meaning", s)
		}
		rating := []string{"good", "hard", "again"}[i]
		form := shadowRating(s.Text, rating, "attempt-"+rating)
		for range 2 {
			if got := decodeEnvelope[any](t, serve(t, h.signedIn(h.handleShadowRating), "/ui/api/shadow", form)); got.View != "shadow_saved" {
				t.Fatalf("rating %q answered %q, want shadow_saved", rating, got.View)
			}
		}
	}
	answers, err := store.AnswersSince(t.Context(), 0, time.Now().Add(-time.Minute))
	if err != nil || len(answers) != 3 {
		t.Errorf("answers = %+v (err %v), want each rating kept once", answers, err)
	}
	if day := getHome(t, h).Day; day.Shadowed != 3 || day.Drills != 0 {
		t.Errorf("day = %+v, want three sentences shadowed and no drill answered", day)
	}
	if view := getShadow(t, h); len(view.Sentences) != 0 {
		t.Errorf("shadowing = %+v after the day's sentences, want none left", view)
	}
}

func TestShadowingAfterTheGoalBringsDueSentences(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, drill.KindSentence)
	importEnglishCourse(t, h)
	shadow := func(key string, at time.Time) {
		t.Helper()
		if err := h.scheduler.RecordAnswer(t.Context(), 0, drill.KindShadow, drill.ShadowRepeat, key, false, study.InputSpoken, at, study.AnswerAttempt{Picked: "again"}); err != nil {
			t.Fatal(err)
		}
	}
	yesterday := time.Now().Add(-24 * time.Hour)
	first := getShadow(t, h).Sentences[0].Text
	shadow(first, yesterday)
	shadow("A sentence of a deleted course.", yesterday)
	if day := getHome(t, h).Day; day.ShadowDue != 1 {
		t.Errorf("due = %d, want only the sentence the learner can still open", day.ShadowDue)
	}
	for _, key := range []string{"One.", "Two.", "Three."} {
		shadow(key, time.Now())
	}
	view := getShadow(t, h)
	if view.Title != "" || len(view.Sentences) != 1 || view.Sentences[0].Text != first {
		t.Errorf("shadowing = %+v, want the due sentence %q", view, first)
	}
}

func TestShadowRatingIsChecked(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, drill.KindSentence)
	importEnglishCourse(t, h)
	text := getShadow(t, h).Sentences[0].Text
	for _, tt := range []struct {
		name string
		form url.Values
		want int
	}{
		{"unknown rating", shadowRating(text, "perfect", "attempt-1"), http.StatusBadRequest},
		{"no attempt", shadowRating(text, "good", ""), http.StatusBadRequest},
		{"sentence of no lesson", shadowRating("Nobody taught this.", "good", "attempt-2"), http.StatusConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if rec := serveStatus(h.signedIn(h.handleShadowRating), "/ui/api/shadow", tt.form); rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
