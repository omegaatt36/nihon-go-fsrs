package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func askOnyomi(t *testing.T, h *Handler, rule string) japanese.OnyomiQuizView {
	t.Helper()
	q := decodeEnvelope[japanese.OnyomiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=onyomi&focus="+rule, nil))
	if q.View != "onyomi_quiz" || q.Data.ItemKey != rule {
		t.Fatalf("question = %q %+v, want one about rule %s", q.View, q.Data, rule)
	}
	return q.Data
}

func answerOnyomi(t *testing.T, h *Handler, rule, char, picked, requestID string) japanese.OnyomiAnswerView {
	t.Helper()
	form := url.Values{"kind": {"onyomi"}, "key": {rule}, "char": {char}, "picked": {picked}, "request_id": {requestID}}
	got := decodeEnvelope[japanese.OnyomiAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form))
	if got.View != "onyomi_result" {
		t.Fatalf("result view = %q", got.View)
	}
	return got.Data
}

func TestOnyomiTeachesAfterAFirstGuess(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	first := decodeEnvelope[japanese.OnyomiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=onyomi", nil)).Data
	if first.ItemKey != domain.OnyomiRules[0].ID || !first.Onyomi.Untaught || first.Onyomi.Zhuyin == "" || first.Onyomi.Taiwanese != "" {
		t.Fatalf("first question = %+v, want the first rule, not taught yet, by its Mandarin sound alone", first)
	}
	if len(first.Options) != 4 || !slices.Contains(first.Options, first.Answer) {
		t.Fatalf("options %v, want four with %s", first.Options, first.Answer)
	}
	got := answerOnyomi(t, h, first.ItemKey, first.Prompt, first.Answer, "a")
	if !got.Correct || !got.Onyomi.Untaught || got.Onyomi.Rule.Text == "" || got.Onyomi.Word == "" {
		t.Errorf("first answer = %+v, want it right and the rule shown for the first time", got)
	}
	if want := (domain.OnyomiTally{BeforeRight: 1, Before: 1}); *got.Onyomi.Tally != want {
		t.Errorf("tally = %+v, want %+v", *got.Onyomi.Tally, want)
	}

	second := askOnyomi(t, h, first.ItemKey)
	if second.Onyomi.Untaught || second.Prompt == first.Prompt {
		t.Errorf("second question = %+v, want another kanji and the rule taught", second)
	}
	got = answerOnyomi(t, h, second.ItemKey, second.Prompt, "", "b")
	if got.Correct || got.Onyomi.Untaught {
		t.Errorf("skipped answer = %+v", got)
	}
	if want := (domain.OnyomiTally{BeforeRight: 1, Before: 1, After: 1}); *got.Onyomi.Tally != want {
		t.Errorf("tally = %+v, want %+v", *got.Onyomi.Tally, want)
	}

	// The browser sends an answer again when its response was lost.
	got = answerOnyomi(t, h, first.ItemKey, first.Prompt, first.Answer, "a")
	if want := (domain.OnyomiTally{BeforeRight: 1, Before: 1, After: 1}); *got.Onyomi.Tally != want {
		t.Errorf("tally after sending an answer again = %+v, want %+v", *got.Onyomi.Tally, want)
	}
}

func TestOnyomiExceptions(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	// 話 is ワ although Mandarin h- predicts カ.
	got := answerOnyomi(t, h, "h", "話", "カ", "a")
	if got.Correct || got.Answer != "ワ" || !got.Onyomi.Exception || !got.Onyomi.FitsRule {
		t.Errorf("answer = %+v, want a wrong reading that fits the rule", got)
	}
	card, ok, err := store.Get(t.Context(), 0, domain.ItemOnyomi, domain.OnyomiGuessDirection, "h")
	if err != nil || !ok || card.Correct != 1 || card.Wrong != 0 {
		t.Errorf("card = %+v, %v, %v; want the rule counted as remembered", card, ok, err)
	}
	if want := (domain.OnyomiTally{Before: 1}); *got.Onyomi.Tally != want {
		t.Errorf("tally = %+v, want the guess counted as a miss", *got.Onyomi.Tally)
	}

	got = answerOnyomi(t, h, "h", "話", "ハ", "b")
	if got.Correct || got.Onyomi.FitsRule {
		t.Errorf("answer = %+v, want neither the reading nor the rule", got)
	}
	// 絵 is mostly エ, and カイ in 絵画.
	if got = answerOnyomi(t, h, "h", "絵", "カイ", "c"); !got.Correct || got.Answer != "エ" || !slices.Equal(got.Onyomi.Others, []string{"カイ"}) {
		t.Errorf("answer = %+v, want the other reading scored right", got)
	}
}

func TestOnyomiCountsOnlyUnstudiedKanji(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), "学生\tがくせい")
	if got := answerOnyomi(t, h, "k", "学", "ガク", "a"); !got.Correct || *got.Onyomi.Tally != (domain.OnyomiTally{}) {
		t.Errorf("tally = %+v, want a kanji met in a word left out", *got.Onyomi.Tally)
	}
	if got := answerOnyomi(t, h, "k", "国", "コク", "b"); got.Onyomi.Tally.After != 1 {
		t.Errorf("tally = %+v, want an unstudied kanji counted", *got.Onyomi.Tally)
	}
}

func TestOnyomiRejectsForgedAnswers(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	for _, form := range []url.Values{
		{"kind": {"onyomi"}, "key": {"nope"}, "char": {"国"}, "picked": {"コク"}},
		{"kind": {"onyomi"}, "key": {"n"}, "char": {"国"}, "picked": {"コク"}},
		{"kind": {"onyomi"}, "key": {"n"}, "picked": {"コク"}},
	} {
		if rec := serveStatus(h.handleAnswer, "/ui/answer", form); rec.Code != 400 {
			t.Errorf("%v = %d, want 400", form, rec.Code)
		}
	}
}

func TestOnyomiDueQueueAndRetry(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	seedProgressDue(t, store, domain.ItemOnyomi, domain.OnyomiGuessDirection, "k", time.Now().Add(-time.Hour))
	got := decodeEnvelope[japanese.OnyomiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "onyomi_quiz" || got.Data.ItemKey != "k" || !got.Data.FromDueQueue || got.Data.Onyomi.Taiwanese == "" || !strings.Contains(got.Data.NextHref, "kind=due") {
		t.Fatalf("due question = %q %+v, want rule k with its Taiwanese reading", got.View, got.Data)
	}
	if href := h.reviewRetryHref(domain.ItemOnyomi, "k", domain.OnyomiGuessDirection, false); !strings.Contains(href, "kind=onyomi") || !strings.Contains(href, "focus=k") {
		t.Errorf("retry href = %q", href)
	}
	if label := h.reviewLabel(domain.ItemOnyomi, "k"); label != "台語 -k 收尾 → ク 或 キ" {
		t.Errorf("review label = %q", label)
	}
	english := httptest.NewRequest(http.MethodGet, "/ui/api/review", nil)
	english.Header.Set("X-Nihongo-Locale", "en")
	if label := h.localReviewLabel(english, domain.ItemOnyomi, "k"); label != "Taiwanese -k → ク or キ" {
		t.Errorf("review label in English = %q", label)
	}
}

func TestOnyomiRulesPageHoldsBackUntaughtRules(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	page := pageNamed(t, h, "onyomi")
	answerOnyomi(t, h, "h", "話", "カ", "a")
	got := decodeEnvelope[japanese.OnyomiRulesView](t, serve(t, h.signedIn(page.Get), "/ui/api/onyomi", nil))
	if got.View != "onyomi_rules" || len(got.Data.Rules) != len(domain.OnyomiRules) || got.Data.Tally.Before != 1 {
		t.Fatalf("page = %q with %d rules, tally %+v", got.View, len(got.Data.Rules), got.Data.Tally)
	}
	for _, r := range got.Data.Rules {
		switch {
		case r.ID == "h":
			if !r.Started || r.Text == "" || len(r.Examples) == 0 || len(r.Exceptions) != 5 || r.Tally.Before != 1 {
				t.Errorf("rule h = %+v, want it explained with its 5 exceptions", r)
			}
		case r.Started || r.From == "" || r.To != "" || r.Text != "" || len(r.Examples)+len(r.Exceptions) != 0:
			t.Errorf("rule %s = %+v, want only the sound it starts from", r.ID, r)
		}
	}
}
