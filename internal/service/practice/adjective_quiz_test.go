package practice

import (
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Every adjective and form must offer four distinct options with exactly one right
// answer, and never offer a correct alternative (ではない) as a wrong one.
func TestAdjectiveQuizEveryItemHasOneAnswer(t *testing.T) {
	q := NewAdjectiveQuiz(testutil.Words())
	for _, form := range domain.AdjForms {
		for _, w := range q.adjectives {
			question := q.Generate(form, domain.SetAllWords, Focus[domain.Word](w.ItemKey()))
			if question.Word.ItemKey() != w.ItemKey() {
				t.Fatalf("%s/%s: focus picked %s", w.Kana, form, question.Word.ItemKey())
			}
			if len(question.Options) != 4 {
				t.Fatalf("%s/%s: options = %v, want four", w.Kana, form, question.Options)
			}
			seen := map[string]bool{}
			for _, o := range question.Options {
				if seen[o] {
					t.Fatalf("%s/%s: duplicate option in %v", w.Kana, form, question.Options)
				}
				seen[o] = true
			}
			if !seen[question.Answer] {
				t.Fatalf("%s/%s: answer %q missing from %v", w.Kana, form, question.Answer, question.Options)
			}
			for _, alt := range domain.AdjAlternatives(w.Kana, question.Class, form) {
				if seen[alt] {
					t.Fatalf("%s/%s: correct alternative %q offered as wrong in %v", w.Kana, form, alt, question.Options)
				}
			}
		}
	}
}

// The first wrong option is the mistake the drill exists for: the other class's ending,
// or the regular ending on いい.
func TestAdjectiveQuizOffersTheClassicMistake(t *testing.T) {
	q := NewAdjectiveQuiz(testutil.Words())
	cases := []struct {
		key  string
		form domain.AdjForm
		trap string
	}{
		{"いい\tいい", domain.AdjNegative, "いくない"},
		{"きれい\tきれい", domain.AdjNegative, "きれくない"},
		{"静か\tしずか", domain.AdjPast, "しずかかった"},
		{"高い\tたかい", domain.AdjNegative, "たかいじゃない"},
	}
	for _, tc := range cases {
		t.Run(tc.key+"/"+string(tc.form), func(t *testing.T) {
			for range 20 {
				question := q.Generate(tc.form, domain.SetAllWords, Focus[domain.Word](tc.key))
				if !slices.Contains(question.Options, tc.trap) {
					t.Fatalf("options = %v, want the classic mistake %q", question.Options, tc.trap)
				}
			}
		})
	}
}

func TestAdjectiveQuizAnswerMatchesGenerate(t *testing.T) {
	q := NewAdjectiveQuiz(testutil.Words())
	question := q.Generate(domain.AdjConditional, domain.SetN5)
	got, ok := q.Answer(question.Word.ItemKey(), domain.AdjConditional)
	if !ok || got.Answer != question.Answer || got.Class != question.Class {
		t.Errorf("Answer = %+v, %v; want the generated answer %q", got, ok, question.Answer)
	}
	if _, ok := q.Answer("書く\tかく", domain.AdjPast); ok {
		t.Error("Answer accepted a verb key")
	}
}

func TestAdjectiveQuizHonorsSetAndPlan(t *testing.T) {
	q := NewAdjectiveQuiz(testutil.Words())
	for range 30 {
		if w := q.Generate(domain.AdjTe, domain.SetN5).Word; !strings.EqualFold(string(w.Level), "n5") {
			t.Fatalf("set=n5 drew %s (%s)", w.Kana, w.Level)
		}
	}
	if _, ok, err := q.GeneratePlanned(domain.AdjTe, domain.SetN5, func([]domain.Word) (int, error) { return -1, nil }); ok || err != nil {
		t.Error("GeneratePlanned served an item the picker refused")
	}
	if len(q.PoolKeys(domain.SetN5)) >= len(q.PoolKeys(domain.SetAllWords)) {
		t.Error("the N5 pool is not narrower than the full pool")
	}
}
