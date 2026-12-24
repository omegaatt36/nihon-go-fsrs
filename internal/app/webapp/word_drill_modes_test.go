package webapp

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// wordDrillCase is one of the two drills over words that can play and take
// typed answers: the lesson word drill and one the app brought. Both have an
// item whose answer is "ice cream".
type wordDrillCase struct {
	name              string
	handler           func(t *testing.T) (*Handler, *sqlite.Store)
	kind              study.ItemKind
	key               string
	recall, listening string
	meaning           string
}

const iceCreamCourse = `{"book":"Snacks","lesson":1,"title":"Food",
 "words":[
  {"ja":"ice cream","kana":"ˈaɪs kriːm","zh":"冰淇淋"},
  {"ja":"bread","kana":"bred","zh":"麵包"},
  {"ja":"coffee","kana":"ˈkɑː.fi","zh":"咖啡"},
  {"ja":"tea","kana":"tiː","zh":"茶"}]}`

func wordDrillCases() []wordDrillCase {
	return []wordDrillCase{
		{
			name: "lesson words", kind: domain.ItemLessonWord, key: "ice cream",
			recall: domain.LessonWordRecall, listening: domain.LessonWordListening, meaning: "冰淇淋",
			handler: func(t *testing.T) (*Handler, *sqlite.Store) {
				h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord)
				if view := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {iceCreamCourse}})).View; view != "course" {
					t.Fatalf("import = %s, want the lesson stored", view)
				}
				return h, store
			},
		},
		{
			name: "a drill the app brought", kind: "snack", key: "ice",
			recall: practice.ChoicePick, listening: practice.ChoiceListening, meaning: "冰淇淋",
			handler: func(t *testing.T) (*Handler, *sqlite.Store) { return newChoiceTestHandlerWith(t, snacksDrill()) },
		},
	}
}

func snacksDrill() practice.ChoiceDrill {
	wrong := []string{"soup", "rice", "milk"}
	return practice.ChoiceDrill{
		Kind: "snack", Title: "點心", TitleEN: "Snacks", Hint: "選出英文。", HintEN: "Pick the English.", Badge: "點",
		ListenHint: "聽英文，選出意思。", ListenHintEN: "Listen and pick the meaning.", Typed: true,
		Items: []practice.ChoiceItem{
			{Key: "ice", Prompt: "冰淇淋", Answer: "ice cream", Reading: "ˈaɪs kriːm", Wrong: wrong},
			{Key: "bread", Prompt: "麵包", Answer: "bread", Wrong: wrong},
			{Key: "coffee", Prompt: "咖啡", Answer: "coffee", Wrong: wrong},
			{Key: "tea", Prompt: "茶", Answer: "tea", Wrong: wrong},
		},
	}
}

// wordQuestion is what both drills' question views share.
type wordQuestion struct {
	Direction   string
	Prompt      string
	Answer      string
	Options     []string
	ItemKey     string
	NextHref    string
	PromptAudio bool
	Speech      string
	Typable     bool
	First       bool
	Reading     string
}

func TestWordDrillsPlayWhatIsLearned(t *testing.T) {
	for _, tt := range wordDrillCases() {
		t.Run(tt.name, func(t *testing.T) {
			h, store := tt.handler(t)
			round := "/ui/quiz?kind=" + string(tt.kind)
			ask := func(target string) wordQuestion {
				t.Helper()
				return decodeEnvelope[wordQuestion](t, serve(t, h.handleQuiz, target, nil)).Data
			}
			played := func(target string) *wordQuestion {
				t.Helper()
				for range 40 {
					if q := ask(target); q.Direction == tt.listening {
						return &q
					}
				}
				return nil
			}
			if q := played(round + "&direction=mixed"); q != nil {
				t.Fatalf("played %+v before any word was learned", q)
			}

			seedLearnedProgress(t, store, tt.kind, tt.recall, tt.key)
			if q := played(round); q != nil {
				t.Fatalf("a round without listening played %+v", q)
			}
			q := played(round + "&direction=mixed")
			if q == nil {
				t.Fatal("a mixed round never played the learned word")
			}
			if q.ItemKey != tt.key || !q.PromptAudio || q.Speech != "ice cream" || q.Answer != tt.meaning || len(q.Options) != 4 || !slices.Contains(q.Options, tt.meaning) {
				t.Errorf("listening question = %+v, want the word played and its meaning among four", q)
			}
			if q.Typable || q.First || q.Reading != "" {
				t.Errorf("listening question = %+v, want nothing that types or gives the word away", q)
			}
			if q.NextHref != round+"&direction=mixed" {
				t.Errorf("NextHref = %q, want the round to stay mixed", q.NextHref)
			}

			form := url.Values{"kind": {string(tt.kind)}, "key": {tt.key}, "direction": {tt.listening}, "picked": {tt.meaning}, "input": {"type"}}
			got := decodeEnvelope[lessonWordAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data
			if !got.Correct || got.Direction != tt.listening || got.Answer != tt.meaning || got.Prompt != "ice cream" || got.Speech != "ice cream" {
				t.Errorf("listening answer = %+v, want the meaning scored and the word shown", got)
			}
			if p, found, err := store.Get(t.Context(), 0, tt.kind, tt.listening, tt.key); err != nil || !found || p.Correct != 1 {
				t.Errorf("listening card = %+v, found %v (err %v), want one right answer", p, found, err)
			}

			seedProgressDue(t, store, tt.kind, tt.listening, tt.key, time.Now().Add(-time.Hour))
			for _, target := range []string{"/ui/quiz?kind=due", h.reviewRetryHref(tt.kind, tt.key, tt.listening, false)} {
				if q := ask(target); q.Direction != tt.listening || q.ItemKey != tt.key {
					t.Errorf("%s asked %+v, want the listening card played", target, q)
				}
			}
			if q := ask(h.reviewRetryHref(tt.kind, tt.key, tt.recall, false)); q.Direction != tt.recall {
				t.Errorf("retry of a recall miss asked %+v", q)
			}
		})
	}
}

func TestWordDrillsTakeTypedAnswers(t *testing.T) {
	for _, tt := range wordDrillCases() {
		t.Run(tt.name, func(t *testing.T) {
			h, store := tt.handler(t)
			q := decodeEnvelope[wordQuestion](t, serve(t, h.handleQuiz, "/ui/quiz?kind="+string(tt.kind)+"&focus="+url.QueryEscape(tt.key), nil)).Data
			if !q.Typable || q.Direction != tt.recall {
				t.Fatalf("question = %+v, want one that can be typed", q)
			}
			for _, answer := range []struct {
				picked, input string
				want          bool
			}{
				{"ice cream", "choice", true},
				{"Ice  cream ", "type", true},
				{"Ice cream", "choice", false},
				{"icecream", "type", false},
				{"", "type", false},
			} {
				form := url.Values{"kind": {string(tt.kind)}, "key": {tt.key}, "direction": {tt.recall}, "picked": {answer.picked}, "input": {answer.input}}
				if got := decodeEnvelope[lessonWordAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data; got.Correct != answer.want {
					t.Errorf("%s answer %q scored %v, want %v", answer.input, answer.picked, got.Correct, answer.want)
				}
			}
			history, err := store.AnswersSince(t.Context(), 0, time.Now().Add(-time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			typed := 0
			for _, a := range history {
				if a.InputMode == study.InputType {
					typed++
				}
			}
			if len(history) != 5 || typed != 3 {
				t.Errorf("history has %d answers, %d typed; want 5 and 3", len(history), typed)
			}
		})
	}
}

// A drill that offers neither ignores a request for it, and a listening card
// it left behind stays out of the review queue.
func TestChoiceDrillWithoutListeningOrTyping(t *testing.T) {
	h, store := newChoiceTestHandler(t)
	seedProgressDue(t, store, capitalKind, practice.ChoiceListening, "it", time.Now().Add(-time.Hour))
	if view := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)).View; view != "due_unavailable" {
		t.Errorf("due = %s, want nothing to review", view)
	}
	q := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=capital&focus=it&direction=listening", nil)).Data
	if q.Direction != practice.ChoicePick || q.Typable || q.PromptAudio {
		t.Errorf("question = %+v, want the item asked from its prompt with options", q)
	}
	form := url.Values{"kind": {"capital"}, "key": {"it"}, "direction": {practice.ChoicePick}, "picked": {"rome"}, "input": {"type"}}
	if got := decodeEnvelope[choiceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data; got.Correct {
		t.Error("a drill without typing scored a typed spelling")
	}
}

func TestMatchesTyped(t *testing.T) {
	for _, tt := range []struct {
		picked, want string
		match        bool
	}{
		{"Went", "went", true},
		{" ice  cream ", "ice cream", true},
		{"don’t", "don't", true},
		{"goed", "went", false},
		{"dont", "don't", false},
	} {
		if got := matchesTyped(tt.picked, tt.want); got != tt.match {
			t.Errorf("matchesTyped(%q, %q) = %v, want %v", tt.picked, tt.want, got, tt.match)
		}
	}
}
