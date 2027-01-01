package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

const (
	maxRolePlayHints      = 3
	maxRolePlayReplyRunes = 400
	maxRolePlayTargets    = 5
)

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
	Scenarios       []string
	Courses         []rolePlayCourseView
	MaxTurns        int
	SaveCorrections bool
	Start           string `json:",omitempty"`
	WeakWords       []rolePlayTarget
}

type rolePlayTarget struct {
	Key  string
	Text string
}

type rolePlayHint struct {
	Text     string
	Reading  string
	Meaning  string
	Furigana []language.RubySegment
}

type rolePlayTurnView struct {
	Reply                string
	Reading              string
	Translation          string
	Furigana             []language.RubySegment
	Corrected            string
	CorrectedTranslation string
	Feedback             string
	Hints                []rolePlayHint
	GoalMet              bool
	TurnsLeft            int
	Ended                bool
	UsedTargets          []string
}

type rolePlayRequest struct {
	Scenario string          `json:"scenario"`
	Lines    []roleplay.Line `json:"lines"`
	Message  string          `json:"message"`
	Course   int64           `json:"course"`
	Targets  []string        `json:"targets"`
}

func rolePlayPrompt(s roleplay.Scenario, req rolePlayRequest, vocabulary *rolePlayVocabulary, targets []string) (string, error) {
	lines := req.Lines
	if lines == nil {
		lines = []roleplay.Line{}
	}
	prompt, err := json.Marshal(struct {
		Scene       map[string]string
		Lines       []roleplay.Line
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

func rolePlayTurnsLeft(req rolePlayRequest) int {
	said := (len(req.Lines) + 1) / 2
	return roleplay.MaxLearnerTurns - said
}

func (h *Handler) parseRolePlayTurn(answer string, req rolePlayRequest) (rolePlayTurnView, error) {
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
	view.Furigana = h.replyRuby(view.Reply, view.Reading)
	for _, key := range req.Targets {
		if req.Message != "" && h.speech.Says(req.Message, key) {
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
		if text == "" || !roleplay.ValidLine(text) {
			continue
		}
		reading := strings.TrimSpace(hint.Reading)
		view.Hints = append(view.Hints, rolePlayHint{Text: text, Reading: reading, Meaning: strings.TrimSpace(hint.Meaning), Furigana: h.replyRuby(text, reading)})
		if len(view.Hints) == maxRolePlayHints {
			break
		}
	}
	return view, nil
}

func (h *Handler) sceneTexts() map[string]map[string]roleplay.SceneText {
	texts := map[string]map[string]roleplay.SceneText{}
	for _, s := range h.scenes {
		if s.Texts != nil {
			texts[s.ID] = s.Texts
		}
	}
	return texts
}

func (h *Handler) handleRolePlayPage(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, ai.RolePlay) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "Role-play requires Gemini to be configured and an allowlisted account.", "情境對話需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	view := rolePlayPageView{MaxTurns: roleplay.MaxLearnerTurns, Courses: h.rolePlayCourses(r.Context(), userID), SaveCorrections: h.corrections != nil}
	view.WeakWords = h.rolePlayWeakWords(r, userID)
	switch scene := r.URL.Query().Get("scene"); {
	case scene == roleplay.DialogueScene, scene == roleplay.WeakWordsScene && len(view.WeakWords) > 0:
		view.Start = scene
	}
	if id, err := strconv.ParseInt(r.URL.Query().Get("course"), 10, 64); err == nil {
		view.Courses = courseFirst(view.Courses, id)
	}
	for _, s := range h.scenes {
		view.Scenarios = append(view.Scenarios, s.ID)
	}
	if err := h.render(w, r, "role_play", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render role play", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) handleRolePlayTurn(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, ai.RolePlay) {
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
	scenario, found := roleplay.FindScenario(h.scenes, req.Scenario)
	dialogue := req.Scenario == roleplay.DialogueScene && req.Course != 0
	targets, targeted := h.rolePlayTargetWords(r.Context(), userID, req)
	if req.Scenario == roleplay.WeakWordsScene && targeted {
		scenario, found = roleplay.WeakWordsScenario(), true
	} else {
		req.Targets = nil
	}
	opening := len(req.Lines) == 0 && req.Message == ""
	if (!found && !dialogue) || (!opening && (!roleplay.ValidHistory(req.Lines) || !roleplay.ValidLine(req.Message))) {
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
			if scenario, found = roleplay.DialogueScenario(lines); !found {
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
	var view rolePlayTurnView
	if !h.ask(w, r, userID, ai.RolePlay, ai.Prompt{Instruction: h.tutor(r).RolePlay, Text: prompt, Schema: rolePlaySchema}, func(answer string) (err error) {
		view, err = h.parseRolePlayTurn(answer, req)
		return err
	}) {
		return
	}
	if err := h.render(w, r, "role_play_turn", view); err != nil {
		slog.WarnContext(r.Context(), "failed to render role-play turn", "error", err)
	}
}

func (h *Handler) replyRuby(text, reading string) []language.RubySegment {
	if reading == "" {
		return nil
	}
	return h.speech.Ruby(text, reading)
}

func courseFirst(courses []rolePlayCourseView, id int64) []rolePlayCourseView {
	for i, c := range courses {
		if c.ID == id {
			out := append([]rolePlayCourseView{c}, courses[:i]...)
			return append(out, courses[i+1:]...)
		}
	}
	return courses
}

func (h *Handler) rolePlayWeakWords(r *http.Request, userID int64) []rolePlayTarget {
	if !h.ai.Enabled() {
		return nil
	}
	words := h.digesterFor(r.Context(), userID).WeakWords(r.Context(), userID, h.learnerNow(r, userID, time.Now()), h.reachedWords(r.Context(), userID), maxRolePlayTargets)
	out := make([]rolePlayTarget, 0, len(words))
	for _, w := range words {
		out = append(out, rolePlayTarget{Key: w.Key, Text: w.Text})
	}
	return out
}

func (h *Handler) rolePlayTargetWords(ctx context.Context, userID int64, req rolePlayRequest) ([]string, bool) {
	if !h.ai.Enabled() || len(req.Targets) == 0 || len(req.Targets) > maxRolePlayTargets {
		return nil, false
	}
	digester := h.digesterFor(ctx, userID)
	out := make([]string, 0, len(req.Targets))
	for _, key := range req.Targets {
		_, meaning, ok := digester.Describe(h.wordKind, key)
		if !ok {
			return nil, false
		}
		out = append(out, h.speech.Label(key)+" = "+meaning)
	}
	return out, true
}
