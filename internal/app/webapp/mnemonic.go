package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// maxMnemonicExamples caps what is kept from the model, whatever it returns.
const maxMnemonicExamples = 3

// mnemonicSchema makes the model answer in the shape parseMnemonic reads.
var mnemonicSchema = map[string]any{
	"type":     "OBJECT",
	"required": []string{"tip", "examples"},
	"properties": map[string]any{
		"tip": map[string]string{"type": "STRING"},
		"examples": map[string]any{
			"type": "ARRAY",
			"items": map[string]any{
				"type":     "OBJECT",
				"required": []string{"japanese", "reading", "meaning"},
				"properties": map[string]any{
					"japanese": map[string]string{"type": "STRING"},
					"reading":  map[string]string{"type": "STRING"},
					"meaning":  map[string]string{"type": "STRING"},
				},
			},
		},
	},
}

type mnemonicView struct {
	Tip      string
	Examples []domain.MnemonicExample
}

func newMnemonicView(m domain.WordMnemonic) *mnemonicView {
	return &mnemonicView{Tip: m.Tip, Examples: m.Examples}
}

// wordProgress gathers a word's rows from every drill that practices
// catalog words, since a miss in any of them shows the learner struggles.
func (h *Handler) wordProgress(ctx context.Context, userID int64, key string) []study.Progress {
	var rows []study.Progress
	for _, kind := range []study.ItemKind{domain.ItemVocab, domain.ItemVerb, domain.ItemAdjective} {
		got, err := h.scheduler.ItemProgress(ctx, userID, kind, key)
		if err != nil {
			slog.WarnContext(ctx, "failed to load word progress", "error", err, "kind", kind)
			continue
		}
		rows = append(rows, got...)
	}
	return rows
}

// mnemonicAllowed reports whether the learner may ask the AI about this word:
// AI is open to them and the word is one of their weak cards.
func (h *Handler) mnemonicAllowed(ctx context.Context, userID int64, key, mark string) bool {
	return h.aiAvailable(userID, domain.AIMnemonic) && domain.WeakWord(mark, h.wordProgress(ctx, userID, key))
}

// savedMnemonic loads the aid the learner asked for earlier, if any.
func (h *Handler) savedMnemonic(r *http.Request, userID int64, key string) *mnemonicView {
	if h.mnemonics == nil {
		return nil
	}
	m, found, err := h.mnemonics.WordMnemonic(r.Context(), userID, key, requestLocale(r))
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load word mnemonic", "error", err)
		return nil
	}
	if !found {
		return nil
	}
	return newMnemonicView(m)
}

// mnemonicPrompt sends only catalog fields; the browser names the word by its
// key and never supplies text for the model.
func mnemonicPrompt(w domain.Word) string {
	prompt, _ := json.Marshal(struct {
		Kanji   string
		Kana    string
		Meaning string
		English string
		Level   string
	}{w.Kanji, w.Kana, w.Simple, w.English, string(w.Level)})
	return string(prompt)
}

func parseMnemonic(answer string, now time.Time) (domain.WordMnemonic, error) {
	var raw struct {
		Tip      string `json:"tip"`
		Examples []struct {
			Japanese string `json:"japanese"`
			Reading  string `json:"reading"`
			Meaning  string `json:"meaning"`
		} `json:"examples"`
	}
	if err := json.Unmarshal([]byte(answer), &raw); err != nil {
		return domain.WordMnemonic{}, fmt.Errorf("decode mnemonic: %w", err)
	}
	m := domain.WordMnemonic{Tip: strings.TrimSpace(raw.Tip), Examples: []domain.MnemonicExample{}, Created: now}
	if m.Tip == "" {
		return domain.WordMnemonic{}, fmt.Errorf("mnemonic has no tip")
	}
	for _, e := range raw.Examples {
		ex := domain.MnemonicExample{Japanese: strings.TrimSpace(e.Japanese), Reading: strings.TrimSpace(e.Reading), Meaning: strings.TrimSpace(e.Meaning)}
		if ex.Japanese == "" {
			continue
		}
		m.Examples = append(m.Examples, ex)
		if len(m.Examples) == maxMnemonicExamples {
			break
		}
	}
	return m, nil
}

// handleWordMnemonic writes a new memory aid for one of the learner's weak
// words and keeps it, replacing any earlier one.
func (h *Handler) handleWordMnemonic(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(userID, domain.AIMnemonic) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "AI memory aids require Gemini to be configured and an allowlisted account.", "AI 記憶法需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "The memory aid request is invalid.", "記憶法請求格式錯誤。"))
		return
	}
	key := r.PostForm.Get("key")
	word, found := h.findWord(r.Context(), userID, key)
	if !found {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "This word is not in the loaded word list.", "目前載入的單字表裡沒有這個單字。"))
		return
	}
	if !domain.WeakWord(h.scheduler.MarksFor(r.Context(), userID)[key], h.wordProgress(r.Context(), userID, key)) {
		renderUserError(w, r, http.StatusForbidden, localeText(r,
			fmt.Sprintf("Memory aids are for weak cards: words you marked weak or missed at least %d times.", domain.WeakWordMisses),
			fmt.Sprintf("記憶法只提供給弱點卡：你標成不熟，或至少答錯 %d 次的單字。", domain.WeakWordMisses)))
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
	release, ok := h.reserveAIUse(w, r, userID, domain.AIMnemonic)
	if !ok {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": h.tutor(r).Mnemonic}}},
		"contents":          []map[string]any{{"role": "user", "parts": []map[string]string{{"text": mnemonicPrompt(word)}}}},
		"generationConfig": map[string]any{
			"maxOutputTokens":  2048,
			"responseMimeType": "application/json",
			"responseSchema":   mnemonicSchema,
		},
	})
	answer, err := tutor.generate(r.Context(), body)
	var m domain.WordMnemonic
	if err == nil {
		m, err = parseMnemonic(answer, time.Now())
	}
	if err != nil {
		release()
		slog.WarnContext(r.Context(), "mnemonic model failed", "error", err)
		renderUserError(w, r, http.StatusBadGateway, localeText(r, "AI could not write a memory aid right now. Please try again later.", "AI 暫時無法產生記憶法，請稍後重試。"))
		return
	}
	if h.mnemonics != nil {
		if err := h.mnemonics.SaveWordMnemonic(r.Context(), userID, key, requestLocale(r), m); err != nil {
			slog.WarnContext(r.Context(), "failed to save word mnemonic", "error", err)
		}
	}
	if err := h.render(w, r, "word_mnemonic", newMnemonicView(m)); err != nil {
		slog.WarnContext(r.Context(), "failed to render word mnemonic", "error", err)
	}
}
