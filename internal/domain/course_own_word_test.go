package domain

import (
	"slices"
	"testing"
)

func TestCourseEntryOwnWord(t *testing.T) {
	tests := []struct {
		name  string
		entry CourseEntry
		want  string
		ok    bool
	}{
		{"kanji with reading", CourseEntry{Word: "田中", Reading: "たなか", Meaning: "人名"}, "田中\tたなか", true},
		{"kana only", CourseEntry{Word: "ぬえぽ", Meaning: "測試"}, "ぬえぽ\tぬえぽ", true},
		{"katakana", CourseEntry{Word: "ピアノ", Meaning: "鋼琴"}, "ピアノ\tピアノ", true},
		{"tilde suffix", CourseEntry{Word: "～さん", Reading: "～さん", Meaning: "先生/小姐"}, "さん\tさん", true},
		{"first of alternatives", CourseEntry{Word: "僕/俺", Reading: "ぼく/おれ", Meaning: "我"}, "僕\tぼく", true},
		{"kanji without reading", CourseEntry{Word: "田中", Meaning: "人名"}, "", false},
		{"reading not kana", CourseEntry{Word: "田中", Reading: "tanaka", Meaning: "人名"}, "", false},
		{"already matched", CourseEntry{Word: "私", Reading: "わたし", ItemKey: "私\tわたし"}, "私\tわたし", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, ok := tt.entry.OwnWord()
			if ok != tt.ok {
				t.Fatalf("OwnWord ok = %v, want %v", ok, tt.ok)
			}
			if ok && (w.ItemKey() != tt.want || w.Simple != tt.entry.Meaning || w.Romaji == "") {
				t.Errorf("OwnWord = %+v, want key %q with the meaning and romaji", w, tt.want)
			}
			if got := tt.entry.Key(); got != tt.want {
				t.Errorf("Key = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOwnWordsDistinct(t *testing.T) {
	courses := []Course{
		{Lessons: []CourseLesson{
			{Number: 1, Entries: []CourseEntry{{Word: "田中", Reading: "たなか", Meaning: "人名"}, {Word: "私", Reading: "わたし", ItemKey: "私\tわたし"}}},
			{Number: 2, Entries: []CourseEntry{{Word: "ピアノ", Meaning: "鋼琴"}}},
		}},
		{Lessons: []CourseLesson{
			{Number: 1, Entries: []CourseEntry{{Word: "田中", Reading: "たなか", Meaning: "田中先生"}}},
		}},
	}
	got := OwnWords(courses)
	var keys []string
	for _, w := range got {
		keys = append(keys, w.ItemKey())
	}
	if !slices.Equal(keys, []string{"田中\tたなか", "ピアノ\tピアノ"}) || got[0].Simple != "人名" {
		t.Errorf("OwnWords = %+v, want 田中 then ピアノ, first meaning kept", got)
	}
}
