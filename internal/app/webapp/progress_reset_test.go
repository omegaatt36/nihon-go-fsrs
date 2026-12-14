package webapp

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestProgressResetErasesOnlyTheChosenDrill(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	verb := findVerb(t, domain.LevelN4)
	kana := findKana(t, domain.KindYoon)
	seedProgressDue(t, store, domain.ItemVerb, string(domain.FormTa), verb.ItemKey(), now.Add(-time.Hour))
	seedProgressDue(t, store, domain.ItemKana, string(domain.DirectionReverse), kana.ItemKey(), now.Add(-time.Hour))

	serve(t, h.handleProgressReset, "/ui/progress/reset", url.Values{"kind": {"verb"}})

	counts, err := h.scheduler.DueCounts(t.Context(), 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if counts[domain.ItemVerb] != 0 || counts[domain.ItemKana] != 1 {
		t.Errorf("due counts after resetting verbs = %v, want verb 0 and kana 1", counts)
	}
}

func TestProgressResetRejectsUnknownDrill(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	if rec := serveStatus(h.handleProgressReset, "/ui/progress/reset", url.Values{"kind": {"everything"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

// The mixed review queue serves the most overdue row; "only" must skip rows of
// drills the learner left out, however overdue they are.
func TestDueQueueOnlyServesChosenDrills(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	kana := findKana(t, domain.KindYoon)
	verb := findVerb(t, domain.LevelN4)
	seedProgressDue(t, store, domain.ItemKana, string(domain.DirectionReverse), kana.ItemKey(), now.Add(-3*time.Hour))
	seedProgressDue(t, store, domain.ItemVerb, string(domain.FormTa), verb.ItemKey(), now.Add(-time.Hour))

	got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&only=verb", nil))
	if kindOfQuestionView[got.View] != "verb" {
		t.Errorf("view %q with only=verb, want a verb question", got.View)
	}
	// The client replaces its round href with this one; losing "only" here lets
	// every later question draw from the drills the learner excluded.
	if want := "/ui/quiz?kind=due&only=verb"; got.Data.NextHref != want {
		t.Errorf("NextHref = %q, want %q", got.Data.NextHref, want)
	}

	got = decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&only=vocab", nil))
	if got.View != "due_unavailable" {
		t.Errorf("view %q with only=vocab and nothing due there, want due_unavailable", got.View)
	}

	if rec := serveStatus(h.handleQuiz, "/ui/quiz?kind=due&only=bogus", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d with an unknown drill, want 400", rec.Code)
	}
}
