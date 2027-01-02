package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
)

func TestSplitEnglish(t *testing.T) {
	long := strings.Repeat("the team kept working on it, ", 20)
	for _, tt := range []struct {
		name, text string
		want       []string
	}{
		{"sentences", "We shipped it. Did it work? Yes!", []string{"We shipped it.", "Did it work?", "Yes!"}},
		{"quotes", `"We're late," she said. "Run!" He ran.`, []string{`"We're late," she said.`, `"Run!"`, "He ran."}},
		{"abbreviations", "Dr. Chen found bugs, e.g. Duplicates, at 9 a.m. today. So did I. Good.", []string{"Dr. Chen found bugs, e.g. Duplicates, at 9 a.m. today.", "So did I.", "Good."}},
		{"decimals and addresses", "Version 1.2 is on example.com now. Try it.", []string{"Version 1.2 is on example.com now.", "Try it."}},
		{"wrapped lines", "We decided to postpone the launch until next week, because\r\nthe migration is not ready. Thanks\r\n\r\nRaiven", []string{"We decided to postpone the launch until next week, because the migration is not ready.", "Thanks", "Raiven"}},
		{"greeting and list", "Hi all,\n- Update the docs\n- Run the tests", []string{"Hi all,", "- Update the docs", "- Run the tests"}},
		{"numbered list", "1. Open the page\n2. Sign in", []string{"1. Open the page", "2. Sign in"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := splitEnglish(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("sentences = %q, want %q", got, tt.want)
			}
		})
	}
	parts := splitEnglish(long)
	if len(parts) < 2 || slices.ContainsFunc(parts, func(s string) bool { return utf8.RuneCountInString(s) > learner.OwnTextLineMaxRunes }) {
		t.Errorf("a sentence of %d characters is cut into %d parts", len(long), len(parts))
	}
	if got := strings.Join(parts, " "); got != strings.TrimSpace(long) {
		t.Errorf("cutting changed the text to %q", got)
	}
}

func testFinder(known ...string) wordFinder {
	lesson := course.Lesson{Number: 1}
	for _, w := range [][2]string{{"meet", "達到（期限）"}, {"follow up", "後續追蹤"}, {"launch", "上線"}, {"run out of time", "時間不夠用了"}} {
		lesson.Entries = append(lesson.Entries, course.Entry{Word: w[0], Meaning: w[1], ItemKey: w[0]})
	}
	p := progress.Words{Introduced: map[string]struct{}{}}
	for _, key := range known {
		p.Introduced[key] = struct{}{}
	}
	return wordFinder{openDictionary(), courseWordForms([]course.Course{{Title: "Test", CurrentLesson: 1, Lessons: []course.Lesson{lesson}}}), p}
}

func TestWordsOfASentence(t *testing.T) {
	f := testFinder()
	for _, tt := range []struct{ name, sentence, want string }{
		{"grammar words are left out", "It is on the table.", "table"},
		{"plurals and past forms", "Two children planned the parties.", "Two children>child planned>plan planned parties>party"},
		{"a past form that is a word too", "She left early.", "left>leave left early"},
		{"a name is left out", "Ask Raiven about Tuesday.", "Ask Tuesday"},
		{"possessives and contractions", "The team's plan isn't ready.", "team's>team plan ready"},
		{"phrases, with their verb changed", "He carried out the work and took a look.", "carried out>carry out work took a look>take a look"},
		{"course phrases", "We're following up and running out of time.", "following up>follow up running out of time>run out of time"},
		{"a form of a course word that has its own entry", "The meeting went well.", "meeting meeting>meet went>go well"},
		{"an address", "See https://example.com/launch/plan or write to team@example.com today.", "See write today"},
		{"a word nobody explains", "The frobnicator works.", "frobnicator works>work works"},
		{"each word once", "Plan the plan.", "Plan"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, w := range f.find(tt.sentence) {
				if strings.EqualFold(w.Surface, w.Text) {
					got = append(got, w.Surface)
				} else {
					got = append(got, w.Surface+">"+w.Text)
				}
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("words = %q, want %q", strings.Join(got, " "), tt.want)
			}
		})
	}
}

func TestCourseMeaningComesFirst(t *testing.T) {
	words := testFinder("launch").find("We launched a database.")
	if len(words) != 2 || words[0].Key != "launch" || words[0].Summary != "上線" || words[0].State != passage.WordMet {
		t.Fatalf("words = %+v, want launch with the meaning of the course, already met", words)
	}
	if words[1].Key != "" || words[1].Reading == "" || words[1].Summary != "" {
		t.Errorf("database = %+v, want its IPA and no meaning to study", words[1])
	}
}

func TestDictionaryIsReadable(t *testing.T) {
	d := openDictionary()
	if len(d.entries) < 50000 || len(d.irregular) < 3000 {
		t.Fatalf("%d words and %d irregular forms", len(d.entries), len(d.irregular))
	}
	for key, e := range d.entries {
		if e.meaning == "" && e.ipa == "" || strings.ContainsAny(e.ipa+e.meaning, "\t") || e.meaning != "" && !strings.HasPrefix(e.meaning, "[") {
			t.Errorf("%q = %+v", key, e)
		}
	}
	for form, base := range d.irregular {
		if _, ok := d.entries[strings.ToLower(base)]; !ok {
			t.Errorf("%q leads to %q, which is missing", form, base)
		}
	}
}

func TestOnlyEnglishTextsAreKept(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	for text, ok := range map[string]bool{
		"See you at 3.": true, "We use 看板 for planning.": true, "": false, "123 !": false, "今天開會討論 roadmap 和明年的計畫": false,
	} {
		if got := notEnglish(r, text) == ""; got != ok {
			t.Errorf("%q accepted = %v, want %v", text, got, ok)
		}
	}
}
