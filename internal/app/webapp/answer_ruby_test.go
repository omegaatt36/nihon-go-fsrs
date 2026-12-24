package webapp

import (
	"net/url"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestSentenceAnswerRuby(t *testing.T) {
	tests := []struct {
		name  string
		kind  string
		key   string
		load  func(*testing.T, *Handler)
		reads domain.RubySegment
	}{
		{name: "sentence drill", kind: "sentence", key: "私は学生です。", load: func(t *testing.T, h *Handler) { importSentenceCourse(t, h) }, reads: domain.RubySegment{Text: "学生", Reading: "がくせい"}},
		{name: "word-order drill", kind: "order", key: "私は友達に写真をもらいました。", load: func(t *testing.T, h *Handler) { importSampleCourse(t, h) }, reads: domain.RubySegment{Text: "写真", Reading: "しゃしん"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			tc.load(t, h)
			res := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {tc.kind}, "key": {tc.key}, "picked": {""}})).Data
			if got := domain.PlainSegments(res.AnswerRuby); got != tc.key {
				t.Errorf("AnswerRuby text = %q, want %q", got, tc.key)
			}
			if !slices.Contains(res.AnswerRuby, tc.reads) {
				t.Errorf("AnswerRuby = %+v, want %+v", res.AnswerRuby, tc.reads)
			}
		})
	}
}
