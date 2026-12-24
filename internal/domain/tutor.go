package domain

import (
	"errors"
	"fmt"
)

// TutorInstructions are the system instructions the AI features send for
// one learner language. They hold everything that names the target language
// or its writing, so a deployment for another language supplies its own.
type TutorInstructions struct {
	// Explain explains a missed drill answer.
	Explain string
	// Mnemonic writes a memory aid and examples for one word.
	Mnemonic string
	// ReadingTutor answers a question about a sentence in a reading.
	ReadingTutor string
	// LiveCoach opens the Live coach's instruction; the server appends the
	// learner's study log for the day.
	LiveCoach string
	// LiveMission opens a Live role-play mission for a scene; the server
	// appends the study data.
	LiveMission func(RolePlayScenario) string
	// LiveReview grades a recorded Live conversation.
	LiveReview string
	// RolePlay plays the partner in a written role-play scene.
	RolePlay string
	// Story writes a short text from the words the learner knows. Optional: an
	// app without it offers no such texts.
	Story string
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

// TutorFor returns the instructions for a learner language, or those of the
// default learner language when the deployment offers no such language.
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
