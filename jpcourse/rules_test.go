package jpcourse

import (
	"errors"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestLessonRules(t *testing.T) {
	in, err := course.Parse(strings.NewReader(`{"book":"W","lessons":[{"lesson":1,"title":"A","verb_forms":[" te ","nai"],"adjective_forms":["past"],"words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`), LessonRules)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if l := in.Lessons[0]; len(l.VerbForms) != 2 || l.VerbForms[0] != "te" || l.VerbForms[1] != "nai" || len(l.AdjectiveForms) != 1 || l.AdjectiveForms[0] != "past" {
		t.Errorf("lesson forms = %v and %v, want te, nai and past", l.VerbForms, l.AdjectiveForms)
	}
	table, err := course.Parse(strings.NewReader("book,lesson,ja,kana,zh,verb_forms\nW,1,本,ほん,書,masu te\nW,1,山,やま,山,\n"), LessonRules)
	if err != nil || len(table.Lessons[0].VerbForms) != 2 {
		t.Errorf("table forms = %+v (err %v), want masu and te from the first row", table.Lessons, err)
	}
	var fieldErr *course.FieldError
	if _, err := course.Parse(strings.NewReader(`{"book":"W","lesson":1,"title":"A","verb_forms":["teh"],"words":[]}`), LessonRules); !errors.As(err, &fieldErr) || fieldErr.Field != "verb_forms" {
		t.Errorf("unknown form: err = %v, want a verb_forms field error", err)
	}
}

func TestKanaHelpers(t *testing.T) {
	for _, s := range []string{"わたし", "コーヒー", "ラーメン", "きっぷ"} {
		if !IsPureKana(s) {
			t.Errorf("IsPureKana(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "漢字", "abc", "えき ", "えき・駅"} {
		if IsPureKana(s) {
			t.Errorf("IsPureKana(%q) = true, want false", s)
		}
	}
	if !IsKanaWord("わたし") || IsKanaWord("コーヒー") || IsKanaWord("駅") || IsKanaWord("") {
		t.Error("unexpected IsKanaWord result")
	}
}
