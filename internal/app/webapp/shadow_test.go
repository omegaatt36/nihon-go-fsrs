package webapp

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestShadowScheduling(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	feed, err := h.reading.Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	a := feed.Articles[0]
	for i, rating := range []string{"again", "hard", "good"} {
		form := url.Values{"article": {a.ID}, "revision": {a.Revision}, "rating": {rating}, "attempt": {"attempt-" + rating}, "sentence": {string(rune('0' + i))}}
		for range 2 {
			serve(t, h.handleShadow, "/ui/api/reading/shadow", form)
		}
		row, found, err := store.Get(t.Context(), 0, domain.ItemShadow, "repeat", shadowKey(a, i))
		if err != nil || !found || row.Correct+row.Wrong != 1 || (row.Wrong == 1) != (i == 0) {
			t.Fatalf("%s: %+v %v", rating, row, err)
		}
		form.Set("rating", []string{"good", "again", "hard"}[i])
		if got := serveStatus(h.handleShadow, "/ui/api/reading/shadow", form); got.Code != http.StatusConflict {
			t.Fatalf("changed rating with saved ID: %d", got.Code)
		}
		form.Set("revision", "stale")
		if got := serveStatus(h.handleShadow, "/ui/api/reading/shadow", form); got.Code != http.StatusConflict {
			t.Fatalf("stale: %d", got.Code)
		}
	}
	r := authenticatedTestRequest(http.MethodGet, "/ui/api/reading", nil)
	due, err := h.shadowDue(r, 0, feed, time.Now().Add(24*time.Hour))
	if err != nil || len(due[a.ID]) != 3 {
		t.Fatalf("due: %v %v", due, err)
	}
	other, err := h.shadowDue(r, 1, feed, time.Now().Add(24*time.Hour))
	if err != nil || len(other) != 0 {
		t.Fatalf("other account: %v %v", other, err)
	}
}
