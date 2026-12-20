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
	wrong("か", "が", "first") // sent again after a lost response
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

func TestMistakePattern(t *testing.T) {
	tests := []struct {
		name            string
		m               domain.MistakeRecord
		pattern, detail string
		ok              bool
	}{
		{"reading slip", domain.MistakeRecord{Kind: domain.ItemVocab, Expected: "きって", Picked: "きて"}, "small_tsu", "", true},
		{"particle pair in either order", domain.MistakeRecord{Kind: domain.ItemParticle, Expected: "が", Picked: "は"}, "particle", "が・は", true},
		{"verb form", domain.MistakeRecord{Kind: domain.ItemVerb, Direction: "te", Expected: "かいて", Picked: "かって"}, "form", "te", true},
		{"unrelated vocab miss", domain.MistakeRecord{Kind: domain.ItemVocab, Expected: "みず", Picked: "やま"}, "", "", false},
		{"particle left blank", domain.MistakeRecord{Kind: domain.ItemParticle, Expected: "を"}, "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pattern, detail, ok := mistakePattern(tt.m)
			if pattern != tt.pattern || detail != tt.detail || ok != tt.ok {
				t.Errorf("mistakePattern = %q, %q, %t, want %q, %q, %t", pattern, detail, ok, tt.pattern, tt.detail, tt.ok)
			}
		})
	}
}
