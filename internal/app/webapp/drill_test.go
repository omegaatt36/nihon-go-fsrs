package webapp

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// A drill missing one of its parts would panic on the first request that
// reaches it, so every registered drill must supply all of them.
func TestRegisteredDrillsAreComplete(t *testing.T) {
	for kind, d := range drills {
		t.Run(string(kind), func(t *testing.T) {
			if d.kind != kind {
				t.Errorf("registered under %q but names %q", kind, d.kind)
			}
			if !slices.Contains(domain.ItemKinds, kind) {
				t.Errorf("%q is not in domain.ItemKinds", kind)
			}
			if d.title == "" || d.titleEN == "" || d.enabled == nil || d.available == nil || d.coverage == nil || d.againHref == nil || d.quiz == nil || d.answer == nil || d.askable == nil || d.ask == nil || d.retryHref == nil {
				t.Errorf("drill %q leaves a part unset", kind)
			}
		})
	}
}

// The review queue, the retry links and the drill screens reach drills only
// through the registry, so a drill kind missing from it could never be asked.
func TestEveryDrillKindIsRegistered(t *testing.T) {
	for _, kind := range domain.ItemKinds {
		if _, ok := drills[kind]; !ok {
			t.Errorf("drill kind %q is not registered", kind)
		}
	}
}
