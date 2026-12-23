package webapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	// maxRolePlayHints caps the suggested replies kept from the model.
	maxRolePlayHints = 3
	// maxRolePlayReplyRunes rejects a partner reply that ignored the brief.
	maxRolePlayReplyRunes = 400
	// maxRolePlayTargets caps the weak words one scene is built around.
	maxRolePlayTargets = 5
)

// rolePlaySchema makes the model answer in the shape parseRolePlayTurn reads.
var rolePlaySchema = map[string]any{
	"type":     "OBJECT",
	"required": []string{"reply", "reading", "translation", "corrected", "corrected_translation", "feedback", "hints", "goal_met"},
	"properties": map[string]any{
		"reply":                 map[string]string{"type": "STRING"},
		"reading":               map[string]string{"type": "STRING"},
		"translation":           map[string]string{"type": "STRING"},
		"corrected":             map[string]string{"type": "STRING"},
		"corrected_translation": map[string]string{"type": "STRING"},
		"feedback":              map[string]string{"type": "STRING"},
		"hints": map[string]any{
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
		"goal_met": map[string]string{"type": "BOOLEAN"},
	},
}

type rolePlayPageView struct {
	Scenarios []string
	// Courses are the textbooks a scene can keep to; the first is the default.
	Courses []rolePlayCourseView
	// MaxTurns is how many lines the learner may say in one scene.
	MaxTurns int
	// SaveCorrections is true when a correction can be added to the sentence drill.
	SaveCorrections bool
	// Start names a scene the page starts at once, for a link from a lesson's
	// dialogue or the weak words scene; empty lets the learner pick.
	Start string `json:",omitempty"`
	// WeakWords are the targets of the weak words scene, which is offered
	// only when there are some.
	WeakWords []rolePlayTarget
}

// rolePlayTarget is a word the weak words scene is built around.
type rolePlayTarget struct {
	Key  string
	Text string
}

type rolePlayHint struct {
	// Text is the line in the language being learned.
	Text    string
	Reading string
	Meaning string
	// Furigana is Text split with each kanji's reading; nil when Reading
	// does not fit it, as for any language without kanji.
	Furigana []domain.RubySegment
}

type rolePlayTurnView struct {
	Reply       string
	Reading     string
	Translation string
	// Furigana is Reply split with each kanji's reading; nil when Reading
	// does not fit it.
	Furigana []domain.RubySegment
	// Corrected, CorrectedTranslation and Feedback are about the learner's
	// last line, when it needed fixing.
	Corrected            string
	CorrectedTranslation string
	Feedback             string
	Hints                []rolePlayHint
	GoalMet              bool
	// TurnsLeft is how many more lines the learner may say in this scene.
	TurnsLeft int
	Ended     bool
	// UsedTargets are the target words the learner's last line used.
	UsedTargets []string
}

type rolePlayRequest struct {
	Scenario string                `json:"scenario"`
	Lines    []domain.RolePlayLine `json:"lines"`
	Message  string                `json:"message"`
	// Course keeps the scene to that textbook's reached lesson and the words
	// the learner knows; 0 keeps it to N5. The lesson dialogue scene needs one.
	Course int64 `json:"course"`
	// Targets are the vocabulary keys the weak words scene is built around.
	Targets []string `json:"targets"`
}

func rolePlayPrompt(s domain.RolePlayScenario, req rolePlayRequest, vocabulary *rolePlayVocabulary, targets []string) (string, error) {
	lines := req.Lines
	if lines == nil {
		lines = []domain.RolePlayLine{}
	}
	prompt, err := json.Marshal(struct {
		Scene       map[string]string
		Lines       []domain.RolePlayLine
		LearnerSays string
		LastTurn    bool
		Vocabulary  *rolePlayVocabulary `json:",omitempty"`
		TargetWords []string            `json:",omitempty"`
	}{
		Scene:       map[string]string{"Partner": s.Partner, "Setting": s.Setting, "Goal": s.Goal},
		Lines:       lines,
		LearnerSays: req.Message,
		LastTurn:    req.Message != "" && rolePlayTurnsLeft(req) == 0,
		Vocabulary:  vocabulary,
		TargetWords: targets,
	})
	if err != nil {
		return "", fmt.Errorf("encode role-play prompt: %w", err)
	}
	return string(prompt), nil
}

// rolePlayTurnsLeft is how many lines the learner may still say once this request is answered.
func rolePlayTurnsLeft(req rolePlayRequest) int {
	said := (len(req.Lines) + 1) / 2
	return domain.RolePlayMaxLearnerTurns - said
}

func parseRolePlayTurn(answer string, req rolePlayRequest) (rolePlayTurnView, error) {
	var got struct {
		Reply                string `json:"reply"`
		Reading              string `json:"reading"`
		Translation          string `json:"translation"`
		Corrected            string `json:"corrected"`
		CorrectedTranslation string `json:"corrected_translation"`
		Feedback             string `json:"feedback"`
		Hints                []struct {
			Text    string `json:"text"`
			Reading string `json:"reading"`
			Meaning string `json:"meaning"`
		} `json:"hints"`
		GoalMet bool `json:"goal_met"`
	}
	if err := json.Unmarshal([]byte(answer), &got); err != nil {
		return rolePlayTurnView{}, fmt.Errorf("decode role-play reply: %w", err)
	}
	reply := strings.TrimSpace(got.Reply)
	if reply == "" || utf8.RuneCountInString(reply) > maxRolePlayReplyRunes {
		return rolePlayTurnView{}, errors.New("role-play reply is empty or too long")
	}
	view := rolePlayTurnView{
		Reply:       reply,
		Reading:     strings.TrimSpace(got.Reading),
		Translation: strings.TrimSpace(got.Translation),
		GoalMet:     got.GoalMet && req.Message != "",
		TurnsLeft:   rolePlayTurnsLeft(req),
		Hints:       []rolePlayHint{},
	}
	view.Furigana = furigana(view.Reply, view.Reading)
	for _, key := range req.Targets {
		if req.Message != "" && domain.SaysWord(req.Message, key) {
			view.UsedTargets = append(view.UsedTargets, key)
		}
	}
	if req.Message != "" {
		view.Corrected = strings.TrimSpace(got.Corrected)
		view.CorrectedTranslation = strings.TrimSpace(got.CorrectedTranslation)
		view.Feedback = strings.TrimSpace(got.Feedback)
	}
	view.Ended = view.GoalMet || view.TurnsLeft == 0
	if view.Ended {
		return view, nil
	}
	for _, hint := range got.Hints {
		text := strings.TrimSpace(hint.Text)
		if text == "" || !domain.ValidRolePlayLine(text) {
			continue
		}
		reading := strings.TrimSpace(hint.Reading)
		view.Hints = append(view.Hints, rolePlayHint{Text: text, Reading: reading, Meaning: strings.TrimSpace(hint.Meaning), Furigana: furigana(text, reading)})
		if len(view.Hints) == maxRolePlayHints {
			break
		}
	}
	return view, nil
}

func (h *Handler) handleRolePlayPage(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AIRolePlay) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "Role-play requires Gemini to be configured and an allowlisted account.", "情境對話需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	view := rolePlayPageView{MaxTurns: domain.RolePlayMaxLearnerTurns, Courses: h.rolePlayCourses(r.Context(), userID), SaveCorrections: h.corrections != nil}
	view.WeakWords = h.rolePlayWeakWords(r, userID)
	switch scene := r.URL.Query().Get("scene"); {
	case scene == domain.LessonDialogueScene, scene == domain.WeakWordsScene && len(view.WeakWords) > 0:
		view.Start = scene
	}
	if id, err := strconv.ParseInt(r.URL.Query().Get("course"), 10, 64); err == nil {
		view.Courses = courseFirst(view.Courses, id)
	}
	for _, s := range domain.RolePlayScenarios() {
		view.Scenarios = append(view.Scenarios, s.ID)
	}
	if err := h.render(w, r, "role_play", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render role play", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleRolePlayTurn returns the partner's next line. The browser keeps the
// scene; the server checks its shape and length, and the model treats it as
// data, so a crafted history can only change the learner's own practice.
func (h *Handler) handleRolePlayTurn(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AIRolePlay) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "Role-play requires Gemini to be configured and an allowlisted account.", "情境對話需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	var req rolePlayRequest
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "The role-play request is invalid.", "情境對話的請求格式錯誤。"))
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	scenario, found := domain.FindRolePlayScenario(req.Scenario)
	dialogue := req.Scenario == domain.LessonDialogueScene && req.Course != 0
	targets, targeted := h.rolePlayTargetWords(req)
	if req.Scenario == domain.WeakWordsScene && targeted {
		scenario, found = domain.WeakWordsScenario(), true
	} else {
		req.Targets = nil
	}
	opening := len(req.Lines) == 0 && req.Message == ""
	if (!found && !dialogue) || (!opening && (!domain.ValidRolePlayHistory(req.Lines) || !domain.ValidRolePlayLine(req.Message))) {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "This scene can't continue. Start it again.", "這段對話無法繼續，請重新開始。"))
		return
	}
	var vocabulary *rolePlayVocabulary
	if req.Course != 0 {
		v, lines, found, err := h.rolePlayScope(r.Context(), userID, req.Course)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load a course for role-play", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if !found {
			renderUserError(w, r, http.StatusNotFound, localeText(r, "That textbook is gone. Pick the scene again.", "找不到這本課本，請重新選擇情境。"))
			return
		}
		if dialogue {
			if scenario, found = domain.DialogueScenario(lines); !found {
				renderUserError(w, r, http.StatusNotFound, localeText(r, "This lesson has no dialogue to replay. Pick another scene.", "這一課沒有可以練習的會話，請選擇其他情境。"))
				return
			}
			v.LessonDialogue = dialogueLines(lines)
		}
		vocabulary = &v
	}
	prompt, err := rolePlayPrompt(scenario, req, vocabulary, targets)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to build role-play prompt", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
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
	release, ok := h.reserveAIUse(w, r, userID, domain.AIRolePlay)
	if !ok {
		return
	}
	body := map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": h.tutor(r).RolePlay}}},
		"contents":          []map[string]any{{"role": "user", "parts": []map[string]string{{"text": prompt}}}},
		"generationConfig": map[string]any{
			"maxOutputTokens":  aiOutputTokens,
			"responseMimeType": "application/json",
			"responseSchema":   rolePlaySchema,
		},
	}
	answer, err := tutor.generate(r.Context(), body)
	var view rolePlayTurnView
	if err == nil {
		view, err = parseRolePlayTurn(answer, req)
	}
	if err != nil {
		release()
		slog.WarnContext(r.Context(), "role-play model failed", "error", err)
		renderUserError(w, r, http.StatusBadGateway, localeText(r, "AI could not reply right now. Please try again.", "AI 暫時無法回應，請再試一次。"))
		return
	}
	if err := h.render(w, r, "role_play_turn", view); err != nil {
		slog.WarnContext(r.Context(), "failed to render role-play turn", "error", err)
	}
}

// furigana splits a line for ruby display, or returns nil when reading is
// empty or does not fit it.
func furigana(text, reading string) []domain.RubySegment {
	if reading == "" {
		return nil
	}
	segs, ok := domain.Furigana(text, reading)
	if !ok {
		return nil
	}
	return segs
}

// courseFirst moves the course with id to the front, where the page takes it
// as the default; the order is unchanged when no course has id.
func courseFirst(courses []rolePlayCourseView, id int64) []rolePlayCourseView {
	for i, c := range courses {
		if c.ID == id {
			out := append([]rolePlayCourseView{c}, courses[:i]...)
			return append(out, courses[i+1:]...)
		}
	}
	return courses
}

// rolePlayWeakWords lists the targets of the weak words scene, or none when
// the learner has no weak or missed words, or Gemini is not configured.
func (h *Handler) rolePlayWeakWords(r *http.Request, userID int64) []rolePlayTarget {
	if h.live == nil {
		return nil
	}
	scope, _ := h.textbookScope(r.Context(), userID)
	words := h.live.digester.WeakWords(r.Context(), userID, h.learnerNow(r, userID, time.Now()), scope.Words, maxRolePlayTargets)
	out := make([]rolePlayTarget, 0, len(words))
	for _, w := range words {
		out = append(out, rolePlayTarget{Key: w.Key, Text: w.Text})
	}
	return out
}

// rolePlayTargetWords writes the request's target keys for the model as
// "漢字(かな) = meaning". ok is false unless every key is a loaded word and
// there are 1 to maxRolePlayTargets of them. The browser picks the keys, so a
// crafted list can only change the learner's own scene.
func (h *Handler) rolePlayTargetWords(req rolePlayRequest) ([]string, bool) {
	if h.live == nil || len(req.Targets) == 0 || len(req.Targets) > maxRolePlayTargets {
		return nil, false
	}
	out := make([]string, 0, len(req.Targets))
	for _, key := range req.Targets {
		_, meaning, ok := h.live.digester.Describe(domain.ItemVocab, key)
		if !ok {
			return nil, false
		}
		out = append(out, keyLabel(key)+" = "+meaning)
	}
	return out, true
}
