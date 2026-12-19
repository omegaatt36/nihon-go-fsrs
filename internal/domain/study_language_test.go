package domain

import "testing"

func TestStudyLanguageValidate(t *testing.T) {
	english := StudyLanguage{Target: "en", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA, SpeechVoice: "en-US"}
	tests := []struct {
		name    string
		lang    StudyLanguage
		wantErr bool
	}{
		{"japanese", Japanese, false},
		{"english for Mandarin speakers", english, false},
		{"no speech voice", StudyLanguage{Target: "en", LearnerLanguages: []string{"zh-TW"}, Reading: ReadingIPA}, true},
		{"no learner language", StudyLanguage{Target: "en", Reading: ReadingIPA, SpeechVoice: "en-US"}, true},
		{"target is also a learner language", StudyLanguage{Target: "en", LearnerLanguages: []string{"en"}, Reading: ReadingIPA, SpeechVoice: "en-US"}, true},
		{"unknown reading aid", StudyLanguage{Target: "en", LearnerLanguages: []string{"zh-TW"}, Reading: "pinyin", SpeechVoice: "en-US"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.lang.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}
