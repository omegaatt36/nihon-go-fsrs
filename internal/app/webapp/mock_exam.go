package webapp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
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

func newMockKey() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}

// sealMockTicket encrypts the ticket, so the page can neither read the
// answers nor change them.
func (h *Handler) sealMockTicket(t mockTicket) (string, error) {
	payload, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	aead, err := mockAEAD(h.mockKey)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, payload, nil)), nil
}

func (h *Handler) openMockTicket(token string, now time.Time) (mockTicket, bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return mockTicket{}, false
	}
	aead, err := mockAEAD(h.mockKey)
	if err != nil || len(sealed) < aead.NonceSize() {
		return mockTicket{}, false
	}
	nonce, body := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	payload, err := aead.Open(nil, nonce, body, nil)
	if err != nil {
		return mockTicket{}, false
	}
	var t mockTicket
	if err := json.Unmarshal(payload, &t); err != nil {
		return mockTicket{}, false
	}
	issued := time.Unix(t.Issued, 0)
	if now.Sub(issued) > mockTicketTTL || issued.After(now.Add(time.Minute)) {
		return mockTicket{}, false
	}
	return t, true
}

func mockAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (h *Handler) handleMockExam(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}
	if h.mockExams == nil {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() || set == domain.SetAllWords {
		set = domain.SetN5
	}
	exam := h.mockExams.Build(set)
	view, ticket := mockExamViews(exam, webpart.RequestLocale(r) == "en")
	if len(ticket.Items) > 0 {
		ticket.Issued = time.Now().Unix()
		token, err := h.sealMockTicket(ticket)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to seal a mock test ticket", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		view.Token = token
	}
	if err := h.render(w, r, "mock", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render a mock test", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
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

func (h *Handler) handleMockGrade(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	ticket, ok := h.openMockTicket(r.PostForm.Get("token"), time.Now())
	if !ok || len(ticket.Items) == 0 {
		renderUserError(w, r, http.StatusConflict, localeText(r, "This mock test has expired. Please start a new one.", "這份模擬考已經失效，請重新開始一份。"))
		return
	}
	choices := r.PostForm["choice"]
	seconds, _ := strconv.Atoi(r.PostForm.Get("seconds"))
	if err := h.render(w, r, "mock_result", h.gradeMock(ticket, choices, seconds)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render a mock test result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// gradeMock scores choices against the ticket. A missing or blank choice
// counts as wrong, as an unanswered question does on the real test.
func (h *Handler) gradeMock(t mockTicket, choices []string, seconds int) mockResultView {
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
			RetryHref: h.drills[study.ItemKind(item.Kind)].RetryHref(item.Key, item.Direction, false),
		})
	}
	return result
}
