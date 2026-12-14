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

// OrderPickFunc selects, from the pool, the index of the sentence to ask.
// Out of range means nothing is eligible.
type OrderPickFunc func(pool []domain.CourseOrder) int

// FocusOrderPicker selects the sentence whose ItemKey equals key. Used by retry
// links and the review queue.
func FocusOrderPicker(key string) OrderPickFunc {
	return func(pool []domain.CourseOrder) int {
		for i, o := range pool {
			if o.ItemKey() == key {
				return i
			}
		}
		return -1
	}
}

// OrderPicker asks the scheduler which sentence to quiz next.
func (s *Scheduler) OrderPicker(ctx context.Context, userID int64, now time.Time) OrderPickFunc {
	return func(pool []domain.CourseOrder) int {
		keys := make([]string, len(pool))
		for i, o := range pool {
			keys[i] = o.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemOrder, domain.OrderArrange, keys, now))
	}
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
