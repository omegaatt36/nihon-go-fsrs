package webapp

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	// explainTicketTTL is how long after a miss the learner can still ask why.
	explainTicketTTL = 30 * time.Minute
	// maxExplainResult keeps a ticket, and so the model prompt, small; a larger
	// result gets no explain button rather than a truncated one.
	maxExplainResult = 12 << 10
)

// explainAAD binds a sealed ticket to this use, so no other sealed payload
// opens as one.
var explainAAD = []byte("explain-ticket")

// explainTicket is a graded result the server sealed after a miss.
type explainTicket struct {
	UserID int64           `json:"u"`
	View   string          `json:"v"`
	Issued int64           `json:"i"`
	Result json.RawMessage `json:"r"`
}

// renderAnswer renders a graded answer. After a miss, when the learner may use
// AI explanations, the result also carries an Explain ticket: the graded
// result sealed by the server, so an explanation covers exactly what was
// graded and the browser cannot turn the endpoint into a free-form prompt.
func (h *Handler) renderAnswer(w http.ResponseWriter, r *http.Request, userID int64, name string, correct bool, view any) error {
	if correct || !h.aiAvailable(r.Context(), userID, domain.AIExplain) {
		return h.render(w, r, name, view)
	}
	result, err := json.Marshal(view)
	if err != nil || len(result) > maxExplainResult {
		return h.render(w, r, name, view)
	}
	ticket, err := h.sealExplainTicket(explainTicket{UserID: userID, View: name, Issued: time.Now().Unix(), Result: result})
	if err != nil {
		slog.WarnContext(r.Context(), "failed to seal explain ticket", "error", err)
		return h.render(w, r, name, view)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result, &fields); err != nil {
		return h.render(w, r, name, view)
	}
	fields["Explain"], _ = json.Marshal(ticket)
	return h.render(w, r, name, fields)
}

func (h *Handler) sealExplainTicket(t explainTicket) (string, error) {
	payload, err := json.Marshal(t)
	if err != nil {
		return "", fmt.Errorf("encode explain ticket: %w", err)
	}
	aead, err := mockAEAD(h.explainKey)
	if err != nil {
		return "", fmt.Errorf("explain cipher: %w", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("explain nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, payload, explainAAD)), nil
}

func (h *Handler) openExplainTicket(token string, now time.Time) (explainTicket, bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return explainTicket{}, false
	}
	aead, err := mockAEAD(h.explainKey)
	if err != nil || len(sealed) < aead.NonceSize() {
		return explainTicket{}, false
	}
	nonce, body := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	payload, err := aead.Open(nil, nonce, body, explainAAD)
	if err != nil {
		return explainTicket{}, false
	}
	var t explainTicket
	if err := json.Unmarshal(payload, &t); err != nil {
		return explainTicket{}, false
	}
	issued := time.Unix(t.Issued, 0)
	if now.Sub(issued) > explainTicketTTL || issued.After(now.Add(time.Minute)) {
		return explainTicket{}, false
	}
	return t, true
}

// explainPrompt is the model's view of a ticket: the drill and the graded
// result, without fields that only drive the page.
func explainPrompt(t explainTicket) (string, error) {
	var result map[string]json.RawMessage
	if err := json.Unmarshal(t.Result, &result); err != nil {
		return "", fmt.Errorf("decode explain result: %w", err)
	}
	for _, field := range []string{"NextHref", "Set", "Input", "Audio", "ExampleAudio", "PitchDemoAudio", "PitchDemoText", "Explain"} {
		delete(result, field)
	}
	if rawWord, ok := result["Word"]; ok {
		result["Word"] = stripAudioFields(rawWord)
	}
	if rawExamples, ok := result["Examples"]; ok {
		var items []json.RawMessage
		if err := json.Unmarshal(rawExamples, &items); err == nil && len(items) > 0 {
			for i, item := range items {
				items[i] = stripAudioFields(item)
			}
			if cleaned, err := json.Marshal(items); err == nil {
				result["Examples"] = cleaned
			}
		}
	}
	drill := strings.TrimSuffix(t.View, "_result")
	if t.View == "result" {
		drill = "kana"
	}
	prompt, err := json.Marshal(struct {
		Drill  string
		Result map[string]json.RawMessage
	}{drill, result})
	if err != nil {
		return "", fmt.Errorf("encode explain prompt: %w", err)
	}
	return string(prompt), nil
}

func stripAudioFields(raw json.RawMessage) json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return raw
	}
	for _, field := range []string{"Audio", "ExampleAudio", "PitchDemoAudio", "PitchDemoText"} {
		delete(obj, field)
	}
	cleaned, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return cleaned
}

// handleExplain explains one missed answer from the ticket its result carried.
func (h *Handler) handleExplain(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AIExplain) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "AI explanations require Gemini to be configured and an allowlisted account.", "AI 解釋需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4*maxExplainResult)
	if err := r.ParseForm(); err != nil {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "The explanation request is invalid.", "解釋請求格式錯誤。"))
		return
	}
	ticket, ok := h.openExplainTicket(r.PostForm.Get("ticket"), time.Now())
	if !ok || ticket.UserID != userID {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "This answer can no longer be explained. Try again on your next miss.", "這題已經無法解釋了，下次答錯時再試一次。"))
		return
	}
	prompt, err := explainPrompt(ticket)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to build explain prompt", "error", err)
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "This answer can no longer be explained. Try again on your next miss.", "這題已經無法解釋了，下次答錯時再試一次。"))
		return
	}
	tutor := h.readingTutor
	select {
	case tutor.active <- struct{}{}:
		defer func() { <-tutor.active }()
	default:
		w.Header().Set("Retry-After", "20")
		renderUserError(w, r, http.StatusTooManyRequests, localeText(r, "AI is answering another question right now. Please try again shortly.", "AI 正在回答其他問題，請稍後重試。"))
		return
	}
	release, ok := h.reserveAIUse(w, r, userID, domain.AIExplain)
	if !ok {
		return
	}
	answer, err := tutor.instruct(r.Context(), h.tutor(r).Explain, prompt)
	if err != nil {
		release()
		slog.WarnContext(r.Context(), "explain model failed", "error", err)
		renderUserError(w, r, http.StatusBadGateway, localeText(r, "AI could not explain this right now. Please try again later.", "AI 暫時無法解釋，請稍後重試。"))
		return
	}
	if err := h.render(w, r, "explain_answer", struct {
		Answer string
	}{answer}); err != nil {
		slog.WarnContext(r.Context(), "failed to render explanation", "error", err)
	}
}
