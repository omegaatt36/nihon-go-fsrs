package drill

import (
	"context"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// KindOrder is the drill that puts the pieces of a course's sentence back in order.
const KindOrder study.ItemKind = "order"

// OrderArrange is the one direction of KindOrder.
const OrderArrange = "arrange"

// OrderQuestion holds the pieces of Sentence out of order.
type OrderQuestion struct {
	Sentence course.CutSentence
	Chunks   []string
}

// OrderPicker picks a sentence to put in order.
func OrderPicker(ctx context.Context, s Scheduler, userID int64, now time.Time) PickFunc[course.CutSentence] {
	return PoolPicker[course.CutSentence](ctx, s, userID, KindOrder, OrderArrange, now)
}

// GenerateOrder shuffles the pieces of a sentence. It reports false when no other order exists.
func GenerateOrder(s course.CutSentence) (OrderQuestion, bool) {
	chunks := slices.Clone(s.Chunks)
	if len(chunks) < 2 {
		return OrderQuestion{}, false
	}
	for range 20 {
		ShuffleOptions(chunks)
		if !slices.Equal(chunks, s.Chunks) {
			return OrderQuestion{Sentence: s, Chunks: chunks}, true
		}
	}
	return OrderQuestion{}, false
}
