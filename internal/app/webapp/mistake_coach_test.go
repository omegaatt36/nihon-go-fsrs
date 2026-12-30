package webapp

import (
	"net/url"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestRecurringMistakesGroupRepeatedSlips(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	h.mistakes = store
	wrong := func(key, picked, requestID string, extra ...string) {
		t.Helper()
		form := url.Values{"kind": {"kana"}, "key": {key}, "mode": {"hiragana"}, "direction": {"forward"}, "picked": {picked}, "request_id": {requestID}}
		for i := 0; i+1 < len(extra); i += 2 {
			form.Set(extra[i], extra[i+1])
		}
		serve(t, h.handleAnswer, "/ui/answer", form)
	}
	review := func() []recurringMistakeView {
		t.Helper()
		return decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data.Recurring
	}

	wrong("か", "が", "first")
	wrong("か", "が", "first")
	wrong("か", "が", "in-round", "retry", "1")
	if got := review(); len(got) != 0 {
		t.Fatalf("one mistake is not yet recurring: %+v", got)
	}

	wrong("た", "だ", "second")
	got := review()
	if len(got) != 1 || got[0].Pattern != string(domain.SlipVoicing) || got[0].Count != 2 || len(got[0].Items) != 2 {
		t.Fatalf("recurring = %+v, want one voicing group of two items", got)
	}
	if it := got[0].Items[0]; it.Expected != "た" || it.Picked != "だ" || it.RetryHref == "" {
		t.Errorf("newest item = %+v, want た answered as だ with a retry link", it)
	}
}
