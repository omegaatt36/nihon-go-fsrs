package practice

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

func TestScopedPickMapsBackToThePool(t *testing.T) {
	pool := []string{"a", "b", "c", "d"}
	first := func(p []string) (int, error) { return 0, nil }
	if got := pickIndex(t, ScopedPick(func(s string) bool { return s == "c" || s == "d" }, first), pool); got != 2 {
		t.Errorf("scoped pick = %d, want 2, the first kept item's index in the pool", got)
	}
	if got := pickIndex(t, ScopedPick(func(string) bool { return false }, first), pool); got != 0 {
		t.Errorf("scoped pick = %d, want the whole pool when nothing is kept", got)
	}
	if got := pickIndex(t, ScopedPick(func(string) bool { return true }, func([]string) (int, error) { return -1, nil }), pool); got != -1 {
		t.Errorf("scoped pick = %d, want -1 when the picker finds nothing", got)
	}
}
