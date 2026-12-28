package jpcourse

import "testing"

func TestOwnWord(t *testing.T) {
	for _, tt := range []struct {
		word, reading, written, kana string
		ok                           bool
	}{
		{"駅", "えき", "駅", "えき", true},
		{"どこ", "", "どこ", "どこ", true},
		{"", "コーヒー", "コーヒー", "コーヒー", true},
		{"～人", "～じん", "人", "じん", true},
		{"駅", "", "", "", false},
		{"駅", "eki", "", "", false},
		{"", "", "", "", false},
	} {
		written, kana, ok := OwnWord(tt.word, tt.reading)
		if written != tt.written || kana != tt.kana || ok != tt.ok {
			t.Errorf("OwnWord(%q, %q) = %q, %q, %v", tt.word, tt.reading, written, kana, ok)
		}
	}
}

func TestSplitReading(t *testing.T) {
	for _, tt := range []struct {
		written, kana, reading string
		ok                     bool
	}{
		{"食べる", "たべる", "た", true},
		{"お茶", "おちゃ", "ちゃ", true},
		{"食べる", "たべり", "", false},
		{"どこ", "どこ", "", false},
		{"駅", "", "", false},
	} {
		if _, _, _, reading, ok := SplitReading(tt.written, tt.kana); reading != tt.reading || ok != tt.ok {
			t.Errorf("SplitReading(%q, %q) = %q, %v", tt.written, tt.kana, reading, ok)
		}
	}
}
