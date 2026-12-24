package webapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestAdjectiveAnswerRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.AdjectiveQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=adjective&form=past&set=all", nil))
	if q.View != "adjective_quiz" || q.Data.Form != domain.AdjPast || q.Data.Answer == "" || len(q.Data.Options) != 4 {
		t.Fatalf("question = %q %+v, want a four-choice past-form adjective_quiz", q.View, q.Data)
	}

	post := func(picked string) japanese.AdjectiveAnswerView {
		form := url.Values{"kind": {"adjective"}, "form": {"past"}, "set": {"all"}, "key": {q.Data.Word.ItemKey()}, "picked": {picked}}
		return decodeEnvelope[japanese.AdjectiveAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	right := post(q.Data.Answer)
	if !right.Correct || right.Answer != q.Data.Answer {
		t.Errorf("correct answer %q scored %+v", q.Data.Answer, right)
	}
	if right.ClassLabel != "い形容詞" && right.ClassLabel != "な形容詞" {
		t.Errorf("class label = %q, want the い/な pattern name", right.ClassLabel)
	}
	if len(right.Forms) != len(domain.AdjForms) || !slices.ContainsFunc(right.Forms, func(r japanese.FormRow) bool { return r.Tested && r.Value == q.Data.Answer }) {
		t.Errorf("form rows = %+v, want every form with the tested past form marked", right.Forms)
	}
	if wrong := post("ZZZ-WRONG-ON-PURPOSE"); wrong.Correct {
		t.Errorf("wrong answer scored %+v, want incorrect", wrong)
	}
}

func TestAdjectiveAnswerRejectsUnknownItem(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{"kind": {"adjective"}, "form": {"past"}, "key": {"本\tほん"}, "picked": {"x"}}
	if rec := serveStatus(h.handleAnswer, "/ui/answer", form); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d for a noun posted as an adjective, want 400", rec.Code)
	}
}

func TestAdjectiveQuizFormAndSetSelectFromQuery(t *testing.T) {
	h := newTestHandler(t)
	for _, tc := range []struct {
		form domain.AdjForm
		set  string
	}{
		{domain.AdjNegative, "n5"},
		{domain.AdjTe, "n4"},
		{domain.AdjConditional, "all"},
	} {
		t.Run(string(tc.form)+"/"+tc.set, func(t *testing.T) {
			q := decodeEnvelope[japanese.AdjectiveQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=adjective&form="+string(tc.form)+"&set="+tc.set, nil)).Data
			if q.Form != tc.form {
				t.Errorf("form = %q, want %q", q.Form, tc.form)
			}
			if tc.set != "all" && !strings.EqualFold(string(q.Word.Level), tc.set) {
				t.Errorf("set=%s drew a %s adjective", tc.set, q.Word.Level)
			}
		})
	}
}

// Stats and review list each drill on its own, so a recorded adjective answer must
// surface a 形容詞 section whose retry link reopens the adjective drill.
func TestAdjectiveSectionsAppearInStatsAndReview(t *testing.T) {
	h := newTestHandlerWithDB(t)
	q := decodeEnvelope[japanese.AdjectiveQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=adjective&form=negative&set=all", nil)).Data
	serve(t, h.handleAnswer, "/ui/answer", url.Values{"kind": {"adjective"}, "form": {"negative"}, "set": {"all"}, "key": {q.Word.ItemKey()}, "picked": {"WRONG-ON-PURPOSE"}})

	if body := serve(t, h.handleStats, "/ui/stats", nil).Body.String(); !strings.Contains(body, "形容詞") {
		t.Errorf("stats missing the 形容詞 section:\n%s", firstLineExcerpt(body))
	}
	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	i := slices.IndexFunc(review.Sections, func(s reviewSectionView) bool { return s.Title == "形容詞" })
	if i < 0 || len(review.Sections[i].Entries) == 0 || !strings.Contains(review.Sections[i].Entries[0].RetryHref, "kind=adjective") {
		t.Errorf("review sections = %+v, want a 形容詞 entry retrying kind=adjective", review.Sections)
	}
}

// A due adjective row comes back through the mixed queue as that adjective and form,
// and answering it updates the adjective row and stays in the queue.
func TestDueQueueServesAdjective(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	var adj domain.Word
	for _, w := range testutil.Words() {
		if c, ok := domain.ClassifyAdjective(w); ok && c == domain.AdjNa && formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			adj = w
			break
		}
	}
	if adj.Kana == "" {
		t.Fatal("no な-adjective safe for a raw-encoded form POST")
	}
	seedDueProgress(t, store, domain.ItemAdjective, string(domain.AdjTe), adj.ItemKey())

	got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&form=negative", nil))
	if got.View != "adjective_quiz" || string(got.Data.Form) != string(domain.AdjTe) || got.Data.Word.ItemKey() != adj.ItemKey() || !got.Data.FromDueQueue {
		t.Fatalf("due question = %q %+v, want the seeded te-form adjective from the queue", got.View, got.Data)
	}
	if href := answerDueCorrect(t, h, got.View, got.Data); href != webpart.DueNextHref() {
		t.Errorf("next href = %q, want the queue", href)
	}
	p, ok, err := store.Get(context.Background(), 0, domain.ItemAdjective, string(domain.AdjTe), adj.ItemKey())
	if err != nil || !ok || p.Correct != 1 {
		t.Errorf("adjective progress = %+v ok=%v err=%v, want one correct answer recorded", p, ok, err)
	}
}
