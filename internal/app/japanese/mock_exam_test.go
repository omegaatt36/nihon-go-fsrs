package japanese

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// catalogHost adds what the drills read while they are built.
type catalogHost struct {
	webpart.Host
	catalog *domain.Catalog
}

func (h catalogHost) Catalog() *domain.Catalog { return h.catalog }

// stubHost is a web app that keeps what a page renders.
type stubHost struct {
	webpart.Host
	view string
	data any
}

func (h *stubHost) Render(_ http.ResponseWriter, _ *http.Request, view string, data any) error {
	h.view, h.data = view, data
	return nil
}

func newTestMockExams(t *testing.T, cat *domain.Catalog, quizzes practice.Quizzes) (mockExams, *stubHost) {
	t.Helper()
	h := &stubHost{}
	return newMockExams(h, quizzes.MockExams(cat.Kanji), Parts(Options{Quizzes: quizzes})(catalogHost{h, cat}).Drills), h
}

func takeMock(t *testing.T, m mockExams, h *stubHost, query string) mockExamView {
	t.Helper()
	m.serve(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ui/api/mock"+query, nil), 0)
	exam, ok := h.data.(mockExamView)
	if h.view != "mock" || !ok {
		t.Fatalf("rendered %q with %T, want a mock test", h.view, h.data)
	}
	return exam
}

func gradeMock(m mockExams, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/ui/api/mock", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	m.grade(rec, req, 0)
	return rec
}

func TestMockExamRoundTrip(t *testing.T) {
	m, h := newTestMockExams(t, testutil.Catalog(), practice.BuildQuizzes(testutil.Catalog()))
	exam := takeMock(t, m, h, "?set=n5")
	if exam.Set != "n5" || exam.Token == "" || exam.Minutes < 1 {
		t.Fatalf("exam = %+v", exam)
	}
	page, err := json.Marshal(exam)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), `"Answer"`) {
		t.Fatal("the exam page must not carry answers")
	}
	ticket, ok := m.open(exam.Token, time.Now())
	if !ok {
		t.Fatal("the server cannot open its own token")
	}
	var shown []mockQuestionView
	for _, s := range exam.Sections {
		shown = append(shown, s.Questions...)
	}
	if len(shown) == 0 || len(shown) != len(ticket.Items) {
		t.Fatalf("page shows %d questions, token holds %d", len(shown), len(ticket.Items))
	}
	for i, item := range ticket.Items {
		if shown[i].Prompt != item.Prompt || !slices.Contains(shown[i].Options, item.Answer) {
			t.Fatalf("question %d %+v does not match token item %+v", i, shown[i], item)
		}
	}

	grade := func(choices []string) mockResultView {
		t.Helper()
		gradeMock(m, url.Values{"token": {exam.Token}, "choice": choices, "seconds": {"95"}})
		result, ok := h.data.(mockResultView)
		if h.view != "mock_result" || !ok {
			t.Fatalf("rendered %q with %T, want a result", h.view, h.data)
		}
		return result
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
	m, h := newTestMockExams(t, testutil.Catalog(), practice.BuildQuizzes(testutil.Catalog()))
	exam := takeMock(t, m, h, "")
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
	m, _ := newTestMockExams(t, testutil.Catalog(), practice.BuildQuizzes(testutil.Catalog()))
	token, err := m.tickets.Seal(mockTicket{Set: "n5", Issued: time.Now().Add(-mockTicketTTL - time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	emptyTicket, err := m.tickets.Seal(mockTicket{Set: "n2", Issued: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	other, otherHost := newTestMockExams(t, testutil.Catalog(), practice.BuildQuizzes(testutil.Catalog()))
	fresh := takeMock(t, other, otherHost, "").Token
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
			if rec := gradeMock(m, url.Values{"token": {tt.token}, "choice": {"x"}}); rec.Code != http.StatusConflict {
				t.Fatalf("status %d, want 409", rec.Code)
			}
		})
	}
}

func TestMockExamEmptyLevelOmitsToken(t *testing.T) {
	cat := domain.DefaultCatalog()
	quizzes := practice.BuildQuizzes(cat)
	m, h := newTestMockExams(t, cat, practice.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word})
	exam := takeMock(t, m, h, "?set=n2")
	if exam.Token != "" || len(exam.Sections) != 0 {
		t.Fatalf("empty N2 exam = %+v, want empty Sections and empty Token", exam)
	}
}
