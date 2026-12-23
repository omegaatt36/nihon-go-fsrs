package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestJapaneseLessonRules(t *testing.T) {
	in, err := course.Parse(strings.NewReader(`{"book":"W","lessons":[{"lesson":1,"title":"A","verb_forms":[" te ","nai"],"adjective_forms":["past"],"words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`), JapaneseLessonRules)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	c := (*VocabIndex)(nil).BuildCourse(in)
	if l := c.Lessons[0]; len(l.VerbForms) != 2 || l.VerbForms[0] != string(FormTe) || l.VerbForms[1] != string(FormNai) || len(l.AdjForms) != 1 || l.AdjForms[0] != string(AdjPast) {
		t.Errorf("lesson forms = %v and %v, want te, nai and past", l.VerbForms, l.AdjForms)
	}
	table, err := course.Parse(strings.NewReader("book,lesson,ja,kana,zh,verb_forms\nW,1,本,ほん,書,masu te\nW,1,山,やま,山,\n"), JapaneseLessonRules)
	if err != nil || len(table.Lessons[0].VerbForms) != 2 {
		t.Errorf("table forms = %+v (err %v), want masu and te from the first row", table.Lessons, err)
	}
	var fieldErr *course.FieldError
	if _, err := course.Parse(strings.NewReader(`{"book":"W","lesson":1,"title":"A","verb_forms":["teh"],"words":[]}`), JapaneseLessonRules); !errors.As(err, &fieldErr) || fieldErr.Field != "verb_forms" {
		t.Errorf("unknown form: err = %v, want a verb_forms field error", err)
	}
}
