package jpquiz

import (
	"context"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type OrderQuestion struct {
	Sentence jpcourse.CourseOrder
	Chunks   []string
}

func OrderPicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) drill.PickFunc[jpcourse.CourseOrder] {
	return drill.PoolPicker[jpcourse.CourseOrder](ctx, s, userID, domain.ItemOrder, domain.OrderArrange, now)
}

func GenerateOrder(o jpcourse.CourseOrder) (OrderQuestion, bool) {
	chunks := slices.Clone(o.Chunks)
	if len(chunks) < 2 {
		return OrderQuestion{}, false
	}
	for range 20 {
		drill.ShuffleOptions(chunks)
		if !slices.Equal(chunks, o.Chunks) {
			return OrderQuestion{Sentence: o, Chunks: chunks}, true
		}
	}
	return OrderQuestion{}, false
}
