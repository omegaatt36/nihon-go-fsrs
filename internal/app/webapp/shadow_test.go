package webapp

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// shadowKey is the item key a sentence's shadowing card is stored under.
func shadowKey(a reading.Article, i int) string {
	return a.ID + ":" + a.Revision + ":" + strconv.Itoa(i)
}

func TestShadowScheduling(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	feed, err := reading.New().Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	a := feed.Articles[0]
	for i, rating := range []string{"again", "hard", "good"} {
		form := url.Values{"article": {a.ID}, "revision": {a.Revision}, "rating": {rating}, "attempt": {"attempt-" + rating}, "sentence": {string(rune('0' + i))}}
		for range 2 {
			serve(t, pageHandler(t, h, "POST reading/shadow"), "/ui/api/reading/shadow", form)
		}
		row, found, err := store.Get(t.Context(), 0, domain.ItemShadow, "repeat", shadowKey(a, i))
		if err != nil || !found || row.Correct+row.Wrong != 1 || (row.Wrong == 1) != (i == 0) {
			t.Fatalf("%s: %+v %v", rating, row, err)
		}
		form.Set("rating", []string{"good", "again", "hard"}[i])
		if got := serveStatus(pageHandler(t, h, "POST reading/shadow"), "/ui/api/reading/shadow", form); got.Code != http.StatusConflict {
			t.Fatalf("changed rating with saved ID: %d", got.Code)
		}
		form.Set("revision", "stale")
		if got := serveStatus(pageHandler(t, h, "POST reading/shadow"), "/ui/api/reading/shadow", form); got.Code != http.StatusConflict {
			t.Fatalf("stale: %d", got.Code)
		}
	}
	for user, want := range map[int64]int{0: 3, 1: 0} {
		due, err := h.scheduler.ShadowDue(t.Context(), user, time.Now().Add(30*24*time.Hour))
		if err != nil || len(due) != want {
			t.Fatalf("account %d has %d due (%v), want %d", user, len(due), err, want)
		}
	}
	missed := shadowKey(a, 5)
	if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemShadow, "repeat", missed, false, study.InputSpoken, time.Now().Add(-24*time.Hour), study.AnswerAttempt{Picked: "again"}); err != nil {
		t.Fatal(err)
	}
	view := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=n5", nil)).Data
	if due := view.ShadowDue; len(due) != 1 || !slices.Equal(due[a.ID], []int{5}) {
		t.Fatalf("due in the reading list = %v, want sentence 5 of %s", due, a.ID)
	}
}
