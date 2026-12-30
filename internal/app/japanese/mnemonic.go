package japanese

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
)

const maxMnemonicExamples = 3

var mnemonicSchema = map[string]any{
	"type":     "OBJECT",
	"required": []string{"tip", "examples"},
	"properties": map[string]any{
		"tip": map[string]string{"type": "STRING"},
		"examples": map[string]any{
			"type": "ARRAY",
			"items": map[string]any{
				"type":     "OBJECT",
				"required": []string{"text", "reading", "meaning"},
				"properties": map[string]any{
					"text":    map[string]string{"type": "STRING"},
					"reading": map[string]string{"type": "STRING"},
					"meaning": map[string]string{"type": "STRING"},
				},
			},
		},
	},
}

type MnemonicView struct {
	Tip      string
	Examples []MnemonicExampleView
}

type MnemonicExampleView struct {
	Japanese string
	Reading  string
	Meaning  string
}

func newMnemonicView(m learner.Mnemonic) *MnemonicView {
	v := &MnemonicView{Tip: m.Tip, Examples: make([]MnemonicExampleView, 0, len(m.Examples))}
	for _, e := range m.Examples {
		v.Examples = append(v.Examples, MnemonicExampleView{Japanese: e.Target, Reading: e.Reading, Meaning: e.Meaning})
	}
	return v
}

func (p wordPages) wordProgress(ctx context.Context, userID int64, key string) []study.Progress {
	var rows []study.Progress
	for _, kind := range []study.ItemKind{domain.ItemVocab, domain.ItemVerb, domain.ItemAdjective} {
		got, err := p.Scheduler().ItemProgress(ctx, userID, kind, key)
		if err != nil {
			slog.WarnContext(ctx, "failed to load word progress", "error", err, "kind", kind)
			continue
		}
		rows = append(rows, got...)
	}
	return rows
}

func (p wordPages) mnemonicAllowed(ctx context.Context, userID int64, key, mark string) bool {
	return p.AIAvailable(ctx, userID, domain.AIMnemonic) && learner.WeakWord(mark, p.wordProgress(ctx, userID, key))
}

func (p wordPages) savedMnemonic(r *http.Request, userID int64, key string) *MnemonicView {
	if p.mnemonics == nil {
		return nil
	}
	m, found, err := p.mnemonics.WordMnemonic(r.Context(), userID, key, webpart.RequestLocale(r))
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load word mnemonic", "error", err)
		return nil
	}
	if !found {
		return nil
	}
	return newMnemonicView(m)
}

// why: only catalog fields may reach the model; the browser names the word by key and must never supply prompt text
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

func parseMnemonic(answer string, now time.Time) (learner.Mnemonic, error) {
	var raw struct {
		Tip      string `json:"tip"`
		Examples []struct {
			Text    string `json:"text"`
			Reading string `json:"reading"`
			Meaning string `json:"meaning"`
		} `json:"examples"`
	}
	if err := json.Unmarshal([]byte(answer), &raw); err != nil {
		return learner.Mnemonic{}, fmt.Errorf("decode mnemonic: %w", err)
	}
	m := learner.Mnemonic{Tip: strings.TrimSpace(raw.Tip), Examples: []learner.MnemonicExample{}, Created: now}
	if m.Tip == "" {
		return learner.Mnemonic{}, fmt.Errorf("mnemonic has no tip")
	}
	for _, e := range raw.Examples {
		ex := learner.MnemonicExample{Target: strings.TrimSpace(e.Text), Reading: strings.TrimSpace(e.Reading), Meaning: strings.TrimSpace(e.Meaning)}
		if ex.Target == "" {
			continue
		}
		m.Examples = append(m.Examples, ex)
		if len(m.Examples) == maxMnemonicExamples {
			break
		}
	}
	return m, nil
}

func (p wordPages) writeMnemonic(w http.ResponseWriter, r *http.Request, userID int64) {
	if !p.AIAvailable(r.Context(), userID, domain.AIMnemonic) {
		webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "AI memory aids require Gemini to be configured and an allowlisted account.", "AI 記憶法需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "The memory aid request is invalid.", "記憶法請求格式錯誤。"))
		return
	}
	key := r.PostForm.Get("key")
	word, found := p.FindWord(r.Context(), userID, key)
	if !found {
		webpart.RenderUserError(w, r, http.StatusNotFound, webpart.LocaleText(r, "This word is not in the loaded word list.", "目前載入的單字表裡沒有這個單字。"))
		return
	}
	if !learner.WeakWord(p.Scheduler().MarksFor(r.Context(), userID)[key], p.wordProgress(r.Context(), userID, key)) {
		webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r,
			fmt.Sprintf("Memory aids are for weak cards: words you marked weak or missed at least %d times.", learner.WeakWordMisses),
			fmt.Sprintf("記憶法只提供給弱點卡：你標成不熟，或至少答錯 %d 次的單字。", learner.WeakWordMisses)))
		return
	}
	var m learner.Mnemonic
	prompt := ai.Prompt{Instruction: p.Tutor(r).Mnemonic, Text: mnemonicPrompt(word), Schema: mnemonicSchema}
	if err := p.AskAI(r.Context(), userID, domain.AIMnemonic, prompt, func(answer string) (err error) {
		m, err = parseMnemonic(answer, time.Now())
		return err
	}); err != nil {
		p.RenderAIError(w, r, domain.AIMnemonic, err)
		return
	}
	if p.mnemonics != nil {
		if err := p.mnemonics.SaveWordMnemonic(r.Context(), userID, key, webpart.RequestLocale(r), m); err != nil {
			slog.WarnContext(r.Context(), "failed to save word mnemonic", "error", err)
		}
	}
	if err := p.Render(w, r, "word_mnemonic", newMnemonicView(m)); err != nil {
		slog.WarnContext(r.Context(), "failed to render word mnemonic", "error", err)
	}
}
