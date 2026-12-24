package webapp

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestMockExamRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	rec := serve(t, h.handleMockExam, "/ui/mock?set=n5", nil)
	exam := decodeEnvelope[mockExamView](t, rec)
	if exam.View != "mock" || exam.Data.Set != "n5" || exam.Data.Token == "" || exam.Data.Minutes < 1 {
		t.Fatalf("exam = %q %+v", exam.View, exam.Data)
	}
	ticket, ok := h.openMockTicket(exam.Data.Token, time.Now())
	if !ok {
		t.Fatal("the server cannot open its own token")
	}
	var shown []mockQuestionView
	for _, s := range exam.Data.Sections {
		shown = append(shown, s.Questions...)
	}
	if len(shown) == 0 || len(shown) != len(ticket.Items) {
		t.Fatalf("page shows %d questions, token holds %d", len(shown), len(ticket.Items))
	}
	for i, item := range ticket.Items {
		if shown[i].Prompt != item.Prompt || !slices.Contains(shown[i].Options, item.Answer) {
			t.Fatalf("question %d %+v does not match token item %+v", i, shown[i], item)
		}
		if strings.Contains(rec.Body.String(), `"Answer"`) {
			t.Fatal("the exam page must not carry answers")
		}
	}

	grade := func(choices []string) mockResultView {
		form := url.Values{"token": {exam.Data.Token}, "choice": choices, "seconds": {"95"}}
		return decodeEnvelope[mockResultView](t, serve(t, h.handleMockGrade, "/ui/mock", form)).Data
	}
	right := make([]string, len(ticket.Items))
	for i, item := range ticket.Items {
		right[i] = item.Answer
	}
	if got := grade(right); got.Correct != got.Total || got.Total != len(right) || len(got.Missed) != 0 || got.Seconds != 95 {
		t.Fatalf("all right: %+v", got)
	}

	// Blank the first answer and drop the last, as a page that ran out of time might.
	partial := slices.Clone(right[:len(right)-1])
	partial[0] = ""
	got := grade(partial)
	if got.Correct != got.Total-2 || len(got.Missed) != 2 {
		t.Fatalf("two missed: %+v", got)
	}
	for _, miss := range got.Missed {
		if miss.Choice != "" || miss.Answer == "" || miss.RetryHref == "" || !strings.HasPrefix(miss.RetryHref, "/ui/quiz?") {
			t.Errorf("miss %+v should name the answer and a retry link", miss)
		}
	}
	sum := 0
	for _, s := range got.Sections {
		sum += s.Total
	}
	if sum != got.Total {
		t.Errorf("section totals add to %d, want %d", sum, got.Total)
	}
}

func TestMockExamSectionsFollowData(t *testing.T) {
	h := newTestHandler(t)
	exam := decodeEnvelope[mockExamView](t, serve(t, h.handleMockExam, "/ui/mock", nil)).Data
	got := make([]string, 0, len(exam.Sections))
	for _, s := range exam.Sections {
		got = append(got, s.Section)
	}
	want := []string{string(practice.MockKanjiReading), string(practice.MockOrthography), string(practice.MockContext), string(practice.MockGrammar)}
	if !slices.Equal(got, want) || len(exam.Missing) != 0 {
		t.Fatalf("sections %v missing %v, want %v with nothing missing", got, exam.Missing, want)
	}

	words, _ := mockExamViews(practice.MockExam{Questions: []practice.MockQuestion{{Section: practice.MockKanjiReading}}}, false)
	if !slices.Equal(words.Missing, []string{string(practice.MockOrthography), string(practice.MockContext), string(practice.MockGrammar)}) {
		t.Errorf("missing = %v", words.Missing)
	}
}

func TestMockGradeRejectsBadTokens(t *testing.T) {
	h := newTestHandler(t)
	token, err := h.sealMockTicket(mockTicket{Set: "n5", Issued: time.Now().Add(-mockTicketTTL - time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	emptyTicket, err := h.sealMockTicket(mockTicket{Set: "n2", Issued: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	other := newTestHandler(t)
	fresh := decodeEnvelope[mockExamView](t, serve(t, other.handleMockExam, "/ui/mock", nil)).Data.Token
	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"garbage", "not-a-token"},
		{"expired", token},
		{"zero items", emptyTicket},
		{"sealed by another server", fresh},
		{"tampered", fresh[:len(fresh)-2] + "AA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveStatus(h.handleMockGrade, "/ui/mock", url.Values{"token": {tt.token}, "choice": {"x"}})
			if rec.Code != 409 {
				t.Fatalf("status %d, want 409", rec.Code)
			}
		})
	}
}

func TestMockExamEmptyLevelOmitsToken(t *testing.T) {
	cat := domain.DefaultCatalog()
	quizzes := practice.BuildQuizzes(cat)
	h, err := newHandler(Params{
		Quizzes:   practice.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word},
		Catalog:   cat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { h.sessions.Close() })
	putSession(t, h.sessions, "test-session", 0)

	exam := decodeEnvelope[mockExamView](t, serve(t, h.handleMockExam, "/ui/mock?set=n2", nil)).Data
	if exam.Token != "" || len(exam.Sections) != 0 {
		t.Fatalf("empty N2 exam = %+v, want empty Sections and empty Token", exam)
	}
}
