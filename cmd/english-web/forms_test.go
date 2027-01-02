package main

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestEnglishForms(t *testing.T) {
	for _, tt := range []struct {
		word string
		name string
		want []string
		not  []string
	}{
		{"task", "s", []string{"tasks"}, nil},
		{"fix", "s", []string{"fixes"}, nil},
		{"reply", "s", []string{"replies"}, nil},
		{"delay", "s", []string{"delays"}, []string{"delaies"}},
		{"plan", "ing", []string{"planning"}, nil},
		{"share", "ing", []string{"sharing"}, nil},
		{"share", "past", []string{"shared"}, nil},
		{"plan", "past", []string{"planned"}, nil},
		{"reply", "past", []string{"replied"}, nil},
		{"delay", "past", []string{"delayed"}, []string{"delaied"}},
		{"go over", "past", []string{"went over"}, []string{"goed over"}},
		{"look into", "past", []string{"looked into"}, []string{"look intoed"}},
		{"look into", "ing", []string{"looking into"}, nil},
		{"Q", "", []string{"Q"}, nil},
	} {
		t.Run(tt.word+"/"+tt.name, func(t *testing.T) {
			got := map[course.WordForm]bool{}
			for _, f := range englishForms(tt.word) {
				got[f] = true
			}
			if !got[course.WordForm{Text: tt.word}] {
				t.Error("the word itself is missing")
			}
			for _, text := range tt.want {
				if !got[course.WordForm{Text: text, Name: tt.name}] {
					t.Errorf("forms %v lack %q", got, text)
				}
			}
			for _, text := range tt.not {
				if got[course.WordForm{Text: text, Name: tt.name}] {
					t.Errorf("forms %v hold %q", got, text)
				}
			}
		})
	}
}
