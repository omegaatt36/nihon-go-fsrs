package japanese

import (
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestProgressRowsNameTheirDirection(t *testing.T) {
	rows := browseItemProgressRows([]study.Progress{{Direction: string(domain.WordReadingMeaning), DueAt: time.Now()}}, time.Now())
	if len(rows) != 1 || rows[0].DirectionKey != string(domain.WordReadingMeaning) {
		t.Fatalf("rows = %+v, want the direction's key", rows)
	}
}
