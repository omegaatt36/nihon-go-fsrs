package japanese

import (
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestParseMnemonicKeepsAtMostThreeExamples(t *testing.T) {
	answer := `{"tip":"t","examples":[` + strings.Repeat(`{"text":"a","reading":"a","meaning":"a"},`, 4) + `{"text":"a","reading":"a","meaning":"a"}]}`
	m, err := parseMnemonic(answer, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Examples) != maxMnemonicExamples {
		t.Errorf("kept %d examples, want %d", len(m.Examples), maxMnemonicExamples)
	}
}

// The frontend translates a word's directions by their key.
func TestProgressRowsNameTheirDirection(t *testing.T) {
	rows := browseItemProgressRows([]study.Progress{{Direction: string(domain.WordReadingMeaning), DueAt: time.Now()}}, time.Now())
	if len(rows) != 1 || rows[0].DirectionKey != string(domain.WordReadingMeaning) {
		t.Fatalf("rows = %+v, want the direction's key", rows)
	}
}
