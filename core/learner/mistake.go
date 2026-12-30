package learner

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Mistake is one wrong answer, for a notebook the learner looks back on.
type Mistake struct {
	Kind      study.ItemKind
	Key       string
	Direction string
	Expected  string
	Picked    string
	At        time.Time
}

type MistakeStore interface {
	// SaveMistake saves a request ID once, so a repeated answer adds nothing.
	SaveMistake(ctx context.Context, userID int64, requestID string, m Mistake) error
	MistakesSince(ctx context.Context, userID int64, since time.Time) ([]Mistake, error)
}
