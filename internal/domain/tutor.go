package domain

import (
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

type TutorInstructions struct {
	Explain      string
	Mnemonic     string
	ReadingTutor string
	LiveCoach    string
	LiveMission  func(roleplay.Scenario) string
	LiveReview   string
	RolePlay     string
	Story        string
}

func (t TutorInstructions) validate() error {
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

func (l StudyLanguage) TutorFor(learner string) TutorInstructions {
	if t, ok := l.Tutor[learner]; ok {
		return t
	}
	if len(l.LearnerLanguages) == 0 {
		return TutorInstructions{}
	}
	return l.Tutor[l.LearnerLanguages[0]]
}

func (l StudyLanguage) validateTutor() error {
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
