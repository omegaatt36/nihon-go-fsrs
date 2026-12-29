package japanese

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestVocabDirectionLabelsIncludeListening(t *testing.T) {
	labels, ok := choiceLabels["vdir"].(map[domain.WordDirection]string)
	if !ok {
		t.Fatalf("vdir labels have type %T", choiceLabels["vdir"])
	}
	for _, d := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening} {
		if labels[d] == "" {
			t.Errorf("vdir labels lack %s", d)
		}
	}
}
