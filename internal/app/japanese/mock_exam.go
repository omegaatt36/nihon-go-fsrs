package japanese

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// mockTicketTTL bounds how long an exam can be handed in after it was built.
const mockTicketTTL = 12 * time.Hour

// mockSecondsPerQuestion sets the suggested time: the N5 vocabulary paper
// allows about this long per question.
const mockSecondsPerQuestion = 40

type mockQuestionView struct {
	Prompt  string
	Options []string
}

type mockSectionView struct {
	Section   string
	Questions []mockQuestionView
}

type mockExamView struct {
	Set      string
	Minutes  int
	Sections []mockSectionView
	// Missing names the sections left out because the data pack lacks
	// their sentences.
	Missing []string
	// Token carries the answers, encrypted, so grading needs no server
	// state and the page cannot read them.
	Token string
}

type mockSectionScore struct {
	Section string
	Correct int
	Total   int
}

type mockMissView struct {
	Section   string
	Prompt    string
	Choice    string
	Answer    string
	Spelling  string
	Reading   string
	Gloss     string
	RetryHref string
}

type mockResultView struct {
	Set      string
	Correct  int
	Total    int
	Seconds  int
	Sections []mockSectionScore
	Missed   []mockMissView
}

// mockTicket is what the token carries. Short JSON names keep the token small.
type mockTicket struct {
	Set    string           `json:"s"`
	Issued int64            `json:"t"`
	Items  []mockTicketItem `json:"q"`
}

type mockTicketItem struct {
	Section   string `json:"c"`
	Prompt    string `json:"p"`
	Answer    string `json:"a"`
	Kind      string `json:"k"`
	Key       string `json:"y"`
	Direction string `json:"d"`
	Spelling  string `json:"w,omitempty"`
	Reading   string `json:"r,omitempty"`
	Gloss     string `json:"g,omitempty"`
}

// mockExams builds and grades mock tests.
type mockExams struct {
	webpart.Host
	builder *practice.MockExamBuilder
	// tickets carry the answers, so a restart voids exams in progress.
	tickets *webpart.Sealer
	// drills link a missed question to its drill.
	drills map[study.ItemKind]webpart.Drill
}

func newMockExams(h webpart.Host, builder *practice.MockExamBuilder, drills []webpart.Drill) mockExams {
	m := mockExams{Host: h, builder: builder, tickets: webpart.NewSealer("mock-exam"), drills: make(map[study.ItemKind]webpart.Drill, len(drills))}
	for _, d := range drills {
		m.drills[d.Kind] = d
	}
	return m
}

func (m mockExams) page() webpart.Page {
	return webpart.Page{Name: "mock", Get: m.serve, Post: m.grade}
}

func (m mockExams) open(token string, now time.Time) (mockTicket, bool) {
	var t mockTicket
	if !m.tickets.Open(token, &t) {
		return mockTicket{}, false
	}
	issued := time.Unix(t.Issued, 0)
	if now.Sub(issued) > mockTicketTTL || issued.After(now.Add(time.Minute)) {
		return mockTicket{}, false
	}
	return t, true
}

func (m mockExams) serve(w http.ResponseWriter, r *http.Request, _ int64) {
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() || set == domain.SetAllWords {
		set = domain.SetN5
	}
	exam := m.builder.Build(set)
	view, ticket := mockExamViews(exam, webpart.RequestLocale(r) == "en")
	if len(ticket.Items) > 0 {
		ticket.Issued = time.Now().Unix()
		token, err := m.tickets.Seal(ticket)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to seal a mock test ticket", "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		view.Token = token
	}
	if err := m.Render(w, r, "mock", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render a mock test", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// mockExamViews splits an exam into what the page shows and what the token keeps.
// The token keeps each word's gloss in English when english is set.
func mockExamViews(exam practice.MockExam, english bool) (mockExamView, mockTicket) {
	view := mockExamView{Set: string(exam.Set)}
	ticket := mockTicket{Set: string(exam.Set)}
	present := map[practice.MockSection]bool{}
	for _, q := range exam.Questions {
		section := string(q.Section)
		if n := len(view.Sections); n == 0 || view.Sections[n-1].Section != section {
			view.Sections = append(view.Sections, mockSectionView{Section: section})
		}
		last := &view.Sections[len(view.Sections)-1]
		last.Questions = append(last.Questions, mockQuestionView{Prompt: q.Prompt, Options: q.Options})
		present[q.Section] = true
		ticket.Items = append(ticket.Items, mockTicketItem{
			Section: section, Prompt: q.Prompt, Answer: q.Answer,
			Kind: string(q.Kind), Key: q.Key, Direction: q.Direction,
			Spelling: q.Word.Kanji, Reading: q.Word.Kana, Gloss: q.Word.Gloss(english),
		})
	}
	for _, plan := range practice.MockPlan {
		if !present[plan.Section] {
			view.Missing = append(view.Missing, string(plan.Section))
		}
	}
	view.Minutes = (len(ticket.Items)*mockSecondsPerQuestion + 59) / 60
	return view, ticket
}

func (m mockExams) grade(w http.ResponseWriter, r *http.Request, _ int64) {
	if err := r.ParseForm(); err != nil {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	ticket, ok := m.open(r.PostForm.Get("token"), time.Now())
	if !ok || len(ticket.Items) == 0 {
		webpart.RenderUserError(w, r, http.StatusConflict, webpart.LocaleText(r, "This mock test has expired. Please start a new one.", "這份模擬考已經失效，請重新開始一份。"))
		return
	}
	choices := r.PostForm["choice"]
	seconds, _ := strconv.Atoi(r.PostForm.Get("seconds"))
	if err := m.Render(w, r, "mock_result", m.score(ticket, choices, seconds)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render a mock test result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// score marks choices against the ticket. A missing or blank choice
// counts as wrong, as an unanswered question does on the real test.
func (m mockExams) score(t mockTicket, choices []string, seconds int) mockResultView {
	result := mockResultView{Set: t.Set, Total: len(t.Items), Seconds: max(seconds, 0)}
	for i, item := range t.Items {
		choice := ""
		if i < len(choices) {
			choice = choices[i]
		}
		if n := len(result.Sections); n == 0 || result.Sections[n-1].Section != item.Section {
			result.Sections = append(result.Sections, mockSectionScore{Section: item.Section})
		}
		score := &result.Sections[len(result.Sections)-1]
		score.Total++
		if choice != "" && choice == item.Answer {
			score.Correct++
			result.Correct++
			continue
		}
		result.Missed = append(result.Missed, mockMissView{
			Section: item.Section, Prompt: item.Prompt, Choice: choice, Answer: item.Answer,
			Spelling: item.Spelling, Reading: item.Reading, Gloss: item.Gloss,
			RetryHref: m.drills[study.ItemKind(item.Kind)].RetryHref(item.Key, item.Direction, false),
		})
	}
	return result
}
