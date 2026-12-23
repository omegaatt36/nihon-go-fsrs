package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type readingTutor struct {
	key      string
	endpoint string
	client   *http.Client
	users    *rateLimiter
	global   *rateLimiter
	active   chan struct{}
	// Pronunciation scoring shares the key but has its own quota.
	speakUsers  *rateLimiter
	speakGlobal *rateLimiter
	speaking    chan struct{}
	// noThinking is set once the model rejects the thinking setting.
	noThinking atomic.Bool
}

// defaultGeminiTextModel answers text requests when no model is configured.
const defaultGeminiTextModel = "gemini-helium"

func newReadingTutor(key, model string) *readingTutor {
	if model == "" {
		model = defaultGeminiTextModel
	}
	return &readingTutor{
		key: key, endpoint: "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(model) + ":generateContent",
		client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
		users:  newRateLimiter(20, time.Hour, 256), global: newRateLimiter(60, time.Hour, 1), active: make(chan struct{}, 2),
		speakUsers: newRateLimiter(60, time.Hour, 256), speakGlobal: newRateLimiter(200, time.Hour, 1), speaking: make(chan struct{}, 2),
	}
}

func (h *Handler) handleReadingAsk(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AIReading) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "AI reading tutor requires Gemini to be configured and an allowlisted account.", "AI 陪讀需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "Question is too long or formatted incorrectly.", "問題內容過長或格式錯誤。"))
		return
	}
	question := strings.TrimSpace(r.PostForm.Get("question"))
	index, err := strconv.Atoi(r.PostForm.Get("sentence"))
	if err != nil || index < 0 || question == "" || utf8.RuneCountInString(question) > 500 {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "Select a sentence and enter a question of up to 500 characters.", "請選一句文章並輸入 500 字以內的問題。"))
		return
	}
	feed, err := h.reading.Load(r.Context(), r.PostForm.Get("source"))
	if err != nil && len(feed.Articles) == 0 {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", r.PostForm.Get("source"), "error", err)
		renderUserError(w, r, http.StatusBadGateway, localeText(r, "Could not load articles right now. Please try again later.", "目前無法取得文章，請稍後重試。"))
		return
	}
	id := r.PostForm.Get("id")
	revision := r.PostForm.Get("revision")
	var contextLines []string
	title, selected := "", ""
	for _, article := range feed.Articles {
		if article.ID != id {
			continue
		}
		if revision == "" || revision != article.Revision {
			renderUserError(w, r, http.StatusConflict, localeText(r, "Please reload this article before asking about a sentence.", "請重新載入這篇文章，再選句提問。"))
			return
		}
		if index >= len(article.Sentences) {
			break
		}
		title = article.Title
		for i := max(0, index-2); i < min(len(article.Sentences), index+3); i++ {
			var b strings.Builder
			for _, s := range article.Sentences[i] {
				b.WriteString(s.Text)
			}
			if i == index {
				selected = b.String()
			}
			contextLines = append(contextLines, b.String())
		}
		break
	}
	if selected == "" {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "Could not find that article or sentence. Please select again.", "找不到指定的文章或句子，請重新選擇。"))
		return
	}
	data := struct {
		Title    string
		Context  []string
		Selected string
		Question string
	}{title, contextLines, selected, question}
	prompt, _ := json.Marshal(data)
	if len(prompt) > 24000 {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "This passage section is too long; please pick a shorter sentence.", "這段內容過長，請選擇較短的句子。"))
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
	now := time.Now()
	if !tutor.users.allow(strconv.FormatInt(userID, 10), now) || !tutor.global.allow("reading", now) {
		w.Header().Set("Retry-After", "3600")
		renderUserError(w, r, http.StatusTooManyRequests, localeText(r, "Hourly AI reading tutor limit reached. Please try again later.", "AI 陪讀已達每小時用量上限，請稍後再試。"))
		return
	}
	release, ok := h.reserveAIUse(w, r, userID, domain.AIReading)
	if !ok {
		return
	}
	answer, err := tutor.instruct(r.Context(), h.tutor(r).ReadingTutor, string(prompt))
	if err != nil {
		release()
		slog.WarnContext(r.Context(), "reading tutor failed", "error", err)
		renderUserError(w, r, http.StatusBadGateway, localeText(r, "AI could not answer right now. Please try again later.", "AI 暫時無法回答，請稍後重試。"))
		return
	}
	if err := h.render(w, r, "reading_answer", struct {
		Answer string
	}{answer}); err != nil {
		slog.WarnContext(r.Context(), "failed to render reading answer", "error", err)
	}
}

// aiOutputTokens caps every text answer. The cap only bounds a runaway
// answer; a model that spends its budget thinking still stops at it, so the
// requests also ask for little thinking.
const aiOutputTokens = 4096

// geminiThinkingLevel asks the model to think little before answering. The
// answers are short JSON or a few sentences, and the model's default thinking
// used up the role-play output budget before it wrote the reply. A model that
// rejects the setting gets every later request without it.
const geminiThinkingLevel = "low"

// instruct sends one user prompt under a system instruction and returns the
// model's text answer.
func (t *readingTutor) instruct(ctx context.Context, instruction, prompt string) (string, error) {
	return t.generate(ctx, map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": instruction}}},
		"contents":          []map[string]any{{"role": "user", "parts": []map[string]string{{"text": prompt}}}},
		"generationConfig":  map[string]any{"maxOutputTokens": aiOutputTokens},
	})
}

// errThinkingRejected reports that the model refused the thinking setting.
var errThinkingRejected = errors.New("model rejected the thinking setting")

// generate posts one generateContent request and returns its non-thought
// text. payload is the request without its thinking setting, which generate
// adds until the model rejects it; the first rejection is retried once
// without it.
func (t *readingTutor) generate(ctx context.Context, payload map[string]any) (string, error) {
	if len(payload) == 0 {
		return "", fmt.Errorf("empty model request")
	}
	config, _ := payload["generationConfig"].(map[string]any)
	if !t.noThinking.Load() {
		answer, err := t.post(ctx, payload, config, true)
		if !errors.Is(err, errThinkingRejected) {
			return answer, err
		}
		if t.noThinking.CompareAndSwap(false, true) {
			slog.WarnContext(ctx, "Gemini text model rejected the thinking setting; sending requests without it")
		}
	}
	return t.post(ctx, payload, config, false)
}

func (t *readingTutor) post(ctx context.Context, payload, config map[string]any, thinking bool) (string, error) {
	if config != nil {
		request := maps.Clone(payload)
		withThinking := maps.Clone(config)
		if thinking {
			withThinking["thinkingConfig"] = map[string]any{"thinkingLevel": geminiThinkingLevel}
		}
		request["generationConfig"] = withThinking
		payload = request
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode model request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", t.key)
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("reading model request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// Gemini names the refused field in a 400's message, such as an
		// unknown thinkingLevel or thinking that this model cannot turn down.
		if thinking && resp.StatusCode == http.StatusBadRequest {
			detail, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
			if strings.Contains(strings.ToLower(string(detail)), "thinking") {
				return "", errThinkingRejected
			}
		}
		return "", fmt.Errorf("reading model status %d", resp.StatusCode)
	}
	var result struct {
		PromptFeedback struct{ BlockReason string }
		UsageMetadata  struct{ ThoughtsTokenCount, CandidatesTokenCount int }
		Candidates     []struct {
			FinishReason string
			Content      struct {
				Parts []struct {
					Text    string
					Thought bool
				}
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", fmt.Errorf("decode reading model response")
	}
	var answer strings.Builder
	var finish string
	if len(result.Candidates) > 0 {
		finish = result.Candidates[0].FinishReason
		for _, part := range result.Candidates[0].Content.Parts {
			if !part.Thought {
				answer.WriteString(part.Text)
			}
		}
	}
	// A JSON answer cut off at the cap cannot be parsed, so report the cap
	// with the token counts instead of a parse error.
	cut := finish == "MAX_TOKENS" && config["responseMimeType"] == "application/json"
	if cut || strings.TrimSpace(answer.String()) == "" {
		return "", fmt.Errorf("model returned no answer (finishReason=%q blockReason=%q thoughtsTokenCount=%d candidatesTokenCount=%d)",
			finish, result.PromptFeedback.BlockReason, result.UsageMetadata.ThoughtsTokenCount, result.UsageMetadata.CandidatesTokenCount)
	}
	return answer.String(), nil
}
