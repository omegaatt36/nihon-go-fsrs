package practice

import (
	"context"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// OrderQuestion gives a textbook sentence's chunks out of order with its
// translation, and asks for the sentence put back together.
type OrderQuestion struct {
	Sentence domain.CourseOrder
	// Chunks is the sentence's chunks shuffled, never in the sentence's own order.
	Chunks []string
}

// OrderPicker asks the scheduler which sentence to quiz next.
func (s *Scheduler) OrderPicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.CourseOrder] {
	return poolPicker[domain.CourseOrder](ctx, s, userID, domain.ItemOrder, domain.OrderArrange, now)
}

// GenerateOrder shuffles o's chunks. ok is false when o has too few chunks
// to shuffle into a different order.
func GenerateOrder(o domain.CourseOrder) (OrderQuestion, bool) {
	chunks := slices.Clone(o.Chunks)
	if len(chunks) < 2 {
		return OrderQuestion{}, false
	}
	for range 20 {
		shuffleStrings(chunks)
		if !slices.Equal(chunks, o.Chunks) {
			return OrderQuestion{Sentence: o, Chunks: chunks}, true
		}
	}
	return OrderQuestion{}, false
}
