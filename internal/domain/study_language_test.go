package domain

import "testing"

func TestStudyLanguageValidate(t *testing.T) {
	tutor := map[string]TutorInstructions{"zh-TW": japaneseTutor["zh-TW"]}
	english := StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}
	noRolePlay := japaneseTutor["zh-TW"]
	noRolePlay.RolePlay = ""
	tests := []struct {
		name    string
		lang    StudyLanguage
		wantErr bool
	}{
		{"japanese", Japanese, false},
		{"english for Mandarin speakers", english, false},
		{"no speech voice", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, Tutor: tutor}, true},
		{"no learner language", StudyLanguage{Target: "en", Name: "English", Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"empty learner language", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{""}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"blank learner language beside a real one", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW", "  "}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"blank target", StudyLanguage{Target: " ", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no target", StudyLanguage{Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"target is also a learner language", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"en"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no name", StudyLanguage{Target: "en", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: tutor}, true},
		{"no tutor instructions", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US"}, true},
		{"tutor instructions for another learner language", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: map[string]TutorInstructions{"en": japaneseTutor["en"]}}, true},
		{"tutor instructions without role-play", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US", Tutor: map[string]TutorInstructions{"zh-TW": noRolePlay}}, true},
		{"unknown reading aid", StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: "pinyin", SpeechVoice: "en-US", Tutor: tutor}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.lang.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}

// A learner language the deployment does not offer gets the default one's
// instructions, as the web app falls back to it.
func TestStudyLanguageTutorFor(t *testing.T) {
	if got := Japanese.TutorFor("en").Explain; got != japaneseExplainEN {
		t.Errorf("TutorFor(en) explains with %q, want the English instructions", got)
	}
	english := StudyLanguage{LearnerLanguages: []string{"zh-TW"}, Tutor: map[string]TutorInstructions{"zh-TW": japaneseTutor["zh-TW"]}}
	if got := english.TutorFor("en").Explain; got != japaneseExplainZH {
		t.Errorf("TutorFor(en) without English explains with %q, want the default learner language's", got)
	}
}
