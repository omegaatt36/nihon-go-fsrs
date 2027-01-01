package webpart

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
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

// Mnemonics writes AI memory aids for the words a learner finds hard. The Store may be nil, which
// keeps none.
type Mnemonics struct {
	Host  Host
	Store learner.MnemonicStore
	// Kinds are the drills whose wrong answers make a word hard.
	Kinds []study.ItemKind
	// Word is what the model is told of a progress key, and whether the learner has such a word.
	Word func(ctx context.Context, userID int64, key string) (about any, found bool)
}

// MnemonicView is a memory aid as the browser app reads it.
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

func (m Mnemonics) progress(ctx context.Context, userID int64, key string) []study.Progress {
	var rows []study.Progress
	for _, kind := range m.Kinds {
		got, err := m.Host.Scheduler().ItemProgress(ctx, userID, kind, key)
		if err != nil {
			slog.WarnContext(ctx, "failed to load word progress", "error", err, "kind", kind)
			continue
		}
		rows = append(rows, got...)
	}
	return rows
}

// Allowed reports whether the learner can ask for an aid for the word, which carries this mark.
func (m Mnemonics) Allowed(ctx context.Context, userID int64, key, mark string) bool {
	return m.Host.AIAvailable(ctx, userID, ai.Mnemonic) && learner.WeakWord(mark, m.progress(ctx, userID, key))
}

// Saved is the aid written earlier in the language of the interface, or nil.
func (m Mnemonics) Saved(r *http.Request, userID int64, key string) *MnemonicView {
	if m.Store == nil {
		return nil
	}
	saved, found, err := m.Store.WordMnemonic(r.Context(), userID, key, RequestLocale(r))
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load word mnemonic", "error", err)
		return nil
	}
	if !found {
		return nil
	}
	return newMnemonicView(saved)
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

// Write answers a request for a new aid for the word named in the form.
func (m Mnemonics) Write(w http.ResponseWriter, r *http.Request, userID int64) {
	if !m.Host.AIAvailable(r.Context(), userID, ai.Mnemonic) {
		RenderUserError(w, r, http.StatusForbidden, LocaleText(r, "AI memory aids require Gemini to be configured and an allowlisted account.", "AI 記憶法需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		RenderUserError(w, r, http.StatusBadRequest, LocaleText(r, "The memory aid request is invalid.", "記憶法請求格式錯誤。"))
		return
	}
	key := r.PostForm.Get("key")
	// why: only the app's own fields may reach the model; the browser names the word by key and must never supply prompt text
	about, found := m.Word(r.Context(), userID, key)
	if !found {
		RenderUserError(w, r, http.StatusNotFound, LocaleText(r, "This word is not in the loaded word list.", "目前載入的單字表裡沒有這個單字。"))
		return
	}
	if !learner.WeakWord(m.Host.Scheduler().MarksFor(r.Context(), userID)[key], m.progress(r.Context(), userID, key)) {
		RenderUserError(w, r, http.StatusForbidden, LocaleText(r,
			fmt.Sprintf("Memory aids are for weak cards: words you marked weak or missed at least %d times.", learner.WeakWordMisses),
			fmt.Sprintf("記憶法只提供給弱點卡：你標成不熟，或至少答錯 %d 次的單字。", learner.WeakWordMisses)))
		return
	}
	text, err := json.Marshal(about)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to encode a word for the model", "error", err)
		RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	var aid learner.Mnemonic
	prompt := ai.Prompt{Instruction: m.Host.Tutor(r).Mnemonic, Text: string(text), Schema: mnemonicSchema}
	if err := m.Host.AskAI(r.Context(), userID, ai.Mnemonic, prompt, func(answer string) (err error) {
		aid, err = parseMnemonic(answer, time.Now())
		return err
	}); err != nil {
		m.Host.RenderAIError(w, r, ai.Mnemonic, err)
		return
	}
	if m.Store != nil {
		if err := m.Store.SaveWordMnemonic(r.Context(), userID, key, RequestLocale(r), aid); err != nil {
			slog.WarnContext(r.Context(), "failed to save word mnemonic", "error", err)
		}
	}
	if err := m.Host.Render(w, r, "word_mnemonic", newMnemonicView(aid)); err != nil {
		slog.WarnContext(r.Context(), "failed to render word mnemonic", "error", err)
	}
}
