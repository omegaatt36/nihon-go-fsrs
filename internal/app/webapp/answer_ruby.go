package webapp

import (
	"context"
	"log/slog"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// headwordRuby gives a drill's correct answer its reading as ruby when the
// answer is the word written in kanji; nil for any other answer, such as a
// meaning or a kana reading.
func headwordRuby(answer string, w domain.Word) []domain.RubySegment {
	if answer != w.Kanji || w.Kanji == w.Kana {
		return nil
	}
	return furigana(w.Kanji, w.Kana)
}

// sentenceRuby gives a correct Japanese sentence the dictionary readings of
// its kanji words; nil when it has none or the dictionary fails to load, so
// the sentence shows plainly.
func (h *Handler) sentenceRuby(ctx context.Context, text string) []domain.RubySegment {
	segs, err := h.reading.Ruby(text)
	if err != nil {
		slog.WarnContext(ctx, "failed to add readings to an answer", "error", err)
		return nil
	}
	if !slices.ContainsFunc(segs, func(s domain.RubySegment) bool { return s.Reading != "" }) {
		return nil
	}
	return segs
}
