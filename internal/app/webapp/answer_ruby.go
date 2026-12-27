package webapp

import (
	"context"
	"log/slog"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func (h *Handler) sentenceRuby(ctx context.Context, text string) []domain.RubySegment {
	if h.dictionary == nil {
		return nil
	}
	segs, err := h.dictionary.Ruby(text)
	if err != nil {
		slog.WarnContext(ctx, "failed to add readings to an answer", "error", err)
		return nil
	}
	if !slices.ContainsFunc(segs, func(s domain.RubySegment) bool { return s.Reading != "" }) {
		return nil
	}
	return segs
}
