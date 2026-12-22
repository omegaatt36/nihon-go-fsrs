package webapp

import (
	"net/url"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestVocabQuizMarksAWordNeverAnswered(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	const target = "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=all"
	asked := decodeEnvelope[vocabQuizView](t, serve(t, h.handleQuiz, target, nil))
	if asked.View != "vocab_quiz" || !asked.Data.First {
		t.Fatalf("question = %s First=%v, want a first sight of a word nobody answered", asked.View, asked.Data.First)
	}
	key := asked.Data.Word.ItemKey()
	answer := url.Values{"kind": {"vocab"}, "key": {key}, "direction": {string(asked.Data.Direction)}, "set": {string(asked.Data.Set)}, "picked": {asked.Data.Answer}}
	if got := decodeEnvelope[struct{}](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).View; got != "vocab_result" {
		t.Fatalf("answer view = %q, want vocab_result", got)
	}
	// Another direction of the same word is no first sight.
	again := decodeEnvelope[vocabQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=meaning_to_reading&set=all&focus="+url.QueryEscape(key), nil))
	if again.Data.Word.ItemKey() != key || again.Data.First {
		t.Errorf("focused question = %q First=%v, want %q asked without the word first", again.Data.Word.ItemKey(), again.Data.First, key)
	}
}

func TestLessonWordQuizShowsTheReadingOnlyAtFirstSight(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord, domain.ItemSentence)
	course := importEnglishCourse(t, h)
	target := "/ui/quiz?kind=lesson_word&course=" + course + "&lesson=1"

	asked := decodeEnvelope[lessonWordQuizView](t, serve(t, h.handleQuiz, target, nil))
	if !asked.Data.First || asked.Data.Reading == "" {
		t.Fatalf("question = %+v, want a first sight with the word's reading", asked.Data)
	}
	seedDueProgress(t, store, domain.ItemLessonWord, domain.LessonWordRecall, "teacher")
	due := decodeEnvelope[lessonWordQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.Data.Answer != "teacher" || due.Data.First || due.Data.Reading != "" {
		t.Errorf("due question = %+v, want the word asked without its reading", due.Data)
	}
}
