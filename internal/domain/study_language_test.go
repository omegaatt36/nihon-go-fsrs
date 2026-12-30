package domain

import "testing"

func TestJapaneseIsComplete(t *testing.T) {
	if err := Japanese.Validate(); err != nil {
		t.Error(err)
	}
	if en, zh := Japanese.TutorFor("en").Explain, Japanese.TutorFor("zh-TW").Explain; en != japaneseExplainEN || zh != japaneseExplainZH {
		t.Errorf("tutors explain with %q and %q, want each learner's own language", en, zh)
	}
}
