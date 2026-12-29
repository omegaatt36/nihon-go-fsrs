package jpquiz

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestKeepFormFallsBackToTheLatestTaught(t *testing.T) {
	taught := []domain.VerbForm{domain.FormMasu, domain.FormTe}
	if got := KeepForm(domain.FormTe, taught); got != domain.FormTe {
		t.Errorf("KeepForm(te) = %s, want te", got)
	}
	if got := KeepForm(domain.FormPassive, taught); got != domain.FormTe {
		t.Errorf("KeepForm(passive) = %s, want te, the latest taught", got)
	}
	if got := KeepForm(domain.FormPassive, nil); got != domain.FormPassive {
		t.Errorf("KeepForm(passive) = %s with no forms named, want passive", got)
	}
}
