package language

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

func tutorExplaining(explain string) Tutor {
	return Tutor{
		Explain: explain, Mnemonic: "mnemonic", ReadingTutor: "reading tutor", LiveCoach: "live coach",
		LiveMission: func(s roleplay.Scenario) string { return s.Goal }, LiveReview: "live review", RolePlay: "role-play",
	}
}

func TestValidate(t *testing.T) {
	tutor := map[string]Tutor{"zh-TW": tutorExplaining("說明")}
	english := Language{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}
	sample := CourseSample{
		I: SampleWord{"I", "aɪ"}, Student: SampleWord{"student", "ˈstuːdənt"}, Book: SampleWord{"book", "bʊk"}, Water: SampleWord{"water", "ˈwɔːtɚ"},
		IAmAStudent: "I'm a student.", AreYouAStudent: "Are you a student?", YesIAm: "Yes, I am.",
	}
	noWater := sample
	noWater.Water = SampleWord{Text: "water"}
	noRolePlay := tutorExplaining("說明")
	noRolePlay.RolePlay = ""
	english.CourseSample = sample
	tests := []struct {
		name    string
		lang    Language
		wantErr bool
	}{
		{"english for Mandarin speakers", english, false},
		{"no speech voice", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, Tutor: tutor}, true},
		{"no learner language", Language{CourseSample: sample, Target: "en", Name: "English", Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"empty learner language", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{""}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"blank learner language beside a real one", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW", "  "}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"blank target", Language{CourseSample: sample, Target: " ", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no target", Language{CourseSample: sample, Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"target is also a learner language", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"en"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no name", Language{CourseSample: sample, Target: "en", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no tutor instructions", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US"}, true},
		{"tutor instructions for another learner language", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: map[string]Tutor{"en": tutorExplaining("explain")}}, true},
		{"tutor instructions without role-play", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: map[string]Tutor{"zh-TW": noRolePlay}}, true},
		{"course sample without a reading", Language{CourseSample: noWater, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"unknown reading aid", Language{CourseSample: sample, Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: "pinyin", SpeechVoice: "en-US", Tutor: tutor}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.lang.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}

func TestTutorFor(t *testing.T) {
	l := Language{LearnerLanguages: []string{"zh-TW", "en"}, Tutor: map[string]Tutor{"zh-TW": tutorExplaining("說明"), "en": tutorExplaining("explain")}}
	for learner, want := range map[string]string{"en": "explain", "zh-TW": "說明", "fr": "說明"} {
		if got := l.TutorFor(learner).Explain; got != want {
			t.Errorf("TutorFor(%s) explains with %q, want %q", learner, got, want)
		}
	}
	if got := (Language{}).TutorFor("en").Explain; got != "" {
		t.Errorf("a language with no learners explains with %q", got)
	}
}
