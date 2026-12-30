package language

import (
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

// Tutor holds the system instructions of each AI feature, in one learner language. Story may be
// empty; the rest are required.
type Tutor struct {
	Explain      string
	Mnemonic     string
	ReadingTutor string
	LiveCoach    string
	LiveMission  func(roleplay.Scenario) string
	LiveReview   string
	RolePlay     string
	Story        string
}

func (t Tutor) validate() error {
	var missing []string
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"explain", t.Explain != ""},
		{"mnemonic", t.Mnemonic != ""},
		{"reading tutor", t.ReadingTutor != ""},
		{"live coach", t.LiveCoach != ""},
		{"live mission", t.LiveMission != nil},
		{"live review", t.LiveReview != ""},
		{"role-play", t.RolePlay != ""},
	} {
		if !f.set {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing %v", missing)
	}
	return nil
}

// TutorFor falls back to the default learner language.
func (l Language) TutorFor(learner string) Tutor {
	if t, ok := l.Tutor[learner]; ok {
		return t
	}
	if len(l.LearnerLanguages) == 0 {
		return Tutor{}
	}
	return l.Tutor[l.LearnerLanguages[0]]
}

func (l Language) validateTutor() error {
	var errs []error
	for _, tag := range l.LearnerLanguages {
		t, ok := l.Tutor[tag]
		if !ok {
			errs = append(errs, fmt.Errorf("study language has no tutor instructions for learner language %q", tag))
			continue
		}
		if err := t.validate(); err != nil {
			errs = append(errs, fmt.Errorf("study language tutor instructions for %q: %w", tag, err))
		}
	}
	return errors.Join(errs...)
}
