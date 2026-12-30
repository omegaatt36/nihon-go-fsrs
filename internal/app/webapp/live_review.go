package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const maxLiveReviewPrompt = 64 << 10

var liveReviewSchema = map[string]any{
	"type":     "OBJECT",
	"required": []string{"items", "corrections"},
	"properties": map[string]any{
		"corrections": map[string]any{
			"type": "ARRAY",
			"items": map[string]any{
				"type":     "OBJECT",
				"required": []string{"said", "corrected", "meaning", "note"},
				"properties": map[string]any{
					"said":      map[string]string{"type": "STRING"},
					"corrected": map[string]string{"type": "STRING"},
					"meaning":   map[string]string{"type": "STRING"},
					"note":      map[string]string{"type": "STRING"},
				},
			},
		},
		"items": map[string]any{
			"type": "ARRAY",
			"items": map[string]any{
				"type":     "OBJECT",
				"required": []string{"index", "outcome", "direction", "learner_said"},
				"properties": map[string]any{
					"index": map[string]string{"type": "INTEGER"},
					"outcome": map[string]any{"type": "STRING", "enum": []string{
						string(live.NotAsked), string(live.Correct), string(live.Hinted),
						string(live.Wrong), string(live.Revealed), string(live.Unclear),
					}},
					"direction":    map[string]any{"type": "STRING", "enum": []string{"to_word", "to_meaning"}},
					"learner_said": map[string]string{"type": "STRING"},
				},
			},
		},
	},
}

func liveItems(d practice.Digest) []live.Item {
	var items []live.Item
	for _, it := range d.Items {
		if it.Kind == domain.ItemVocab && it.Key != "" {
			items = append(items, live.Item{Key: it.Key, Text: it.Text, Meaning: it.Meaning})
		}
	}
	return items
}

type liveReviewItemView struct {
	Index       int
	Text        string
	Meaning     string
	Outcome     live.Outcome
	ToMeaning   bool
	LearnerSaid string
	Writes      bool
	Correct     bool
	Applied     bool
}

type liveCorrectionView struct {
	Said    string
	Target  string
	Meaning string
	Note    string
}

type liveReviewView struct {
	SessionID       int64
	Applied         bool
	Expired         bool
	Items           []liveReviewItemView
	Corrections     []liveCorrectionView
	SaveCorrections bool
}

func (h *Handler) newLiveReviewView(id int64, s live.ReviewSession, review live.Review, now time.Time) liveReviewView {
	view := liveReviewView{
		SessionID: id, Applied: s.Applied, Expired: now.Sub(s.StartedAt) > live.ReviewWindow,
		Items: []liveReviewItemView{}, Corrections: []liveCorrectionView{}, SaveCorrections: h.corrections != nil,
	}
	for _, c := range review.Corrections {
		view.Corrections = append(view.Corrections, liveCorrectionView{Said: c.Said, Target: c.Target, Meaning: c.Meaning, Note: c.Note})
	}
	for i, it := range review.Items {
		if it.Outcome == live.NotAsked {
			continue
		}
		correct, writes := it.Outcome.Writes()
		view.Items = append(view.Items, liveReviewItemView{
			Index: i, Text: it.Item.Text, Meaning: it.Item.Meaning, Outcome: it.Outcome,
			ToMeaning: it.Direction == string(domain.WordReadingMeaning), LearnerSaid: it.LearnerSaid,
			Writes: writes, Correct: correct, Applied: it.Applied,
		})
	}
	return view
}

func (h *Handler) liveReviewAvailable(ctx context.Context, userID int64) bool {
	return h.ai.Enabled() && h.liveReviews != nil && h.liveSessions != nil && h.liveAllowed(ctx, userID)
}

func (h *Handler) handleLiveReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.liveReviewAvailable(r.Context(), userID) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "Voice chat results are not available for this account.", "這個帳號無法使用語音對話結果。"))
		return
	}
	var body struct {
		SessionID int64       `json:"session_id"`
		Turns     []live.Turn `json:"turns"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLiveTranscriptBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SessionID <= 0 || len(body.Turns) > maxLiveTurns || !validLiveTurns(body.Turns) {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "The conversation could not be read.", "無法讀取這段對話。"))
		return
	}
	ctx := r.Context()
	if len(body.Turns) > 0 {
		if _, err := h.liveSessions.SaveLiveTranscript(ctx, userID, body.SessionID, body.Turns); err != nil {
			slog.WarnContext(ctx, "failed to save live transcript before review", "error", err)
		}
	}
	session, found, err := h.liveReviews.LiveReviewSession(ctx, userID, body.SessionID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load live session for review", "error", err)
		renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not load the conversation. Please try again.", "暫時無法讀取這段對話，請稍後重試。"))
		return
	}
	if !found {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "This conversation was not found.", "找不到這段對話。"))
		return
	}
	now := time.Now()
	if session.Review != nil {
		h.renderLiveReview(w, r, h.newLiveReviewView(body.SessionID, session, *session.Review, now))
		return
	}
	if now.Sub(session.StartedAt) > live.ReviewWindow || (len(session.Items) == 0 && h.corrections == nil) || !hasLearnerTurn(session.Turns) {
		h.renderLiveReview(w, r, h.newLiveReviewView(body.SessionID, session, live.Review{}, now))
		return
	}

	prompt, err := liveReviewPrompt(session)
	if err != nil {
		slog.ErrorContext(ctx, "failed to build live review prompt", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	var review live.Review
	if !h.ask(w, r, userID, ai.LiveReview, ai.Prompt{Instruction: h.tutor(r).LiveReview, Text: prompt, Schema: liveReviewSchema}, func(answer string) (err error) {
		review, err = h.parseLiveReview(answer, session)
		return err
	}) {
		return
	}
	saved, err := h.liveReviews.SaveLiveReview(ctx, userID, body.SessionID, review)
	if err != nil {
		slog.ErrorContext(ctx, "failed to save live review", "error", err)
		renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not save the results. Please try again.", "暫時無法儲存結果，請稍後重試。"))
		return
	}
	if !saved {
		if session, found, err = h.liveReviews.LiveReviewSession(ctx, userID, body.SessionID); err == nil && found && session.Review != nil {
			review = *session.Review
		}
	}
	h.renderLiveReview(w, r, h.newLiveReviewView(body.SessionID, session, review, now))
}

func liveReviewPrompt(s live.ReviewSession) (string, error) {
	type item struct {
		Index   int
		Word    string
		Meaning string
	}
	items := make([]item, len(s.Items))
	for i, it := range s.Items {
		items[i] = item{i, it.Text, it.Meaning}
	}
	turns := s.Turns
	for {
		prompt, err := json.Marshal(struct {
			Items      []item
			Transcript []live.Turn
		}{items, turns})
		if err != nil {
			return "", fmt.Errorf("encode live review prompt: %w", err)
		}
		if len(prompt) <= maxLiveReviewPrompt || len(turns) == 0 {
			return string(prompt), nil
		}
		turns = turns[:len(turns)*3/4]
	}
}

func (h *Handler) parseLiveReview(answer string, s live.ReviewSession) (live.Review, error) {
	var raw struct {
		Items []struct {
			Index       int    `json:"index"`
			Outcome     string `json:"outcome"`
			Direction   string `json:"direction"`
			LearnerSaid string `json:"learner_said"`
		} `json:"items"`
		Corrections []struct {
			Said      string `json:"said"`
			Corrected string `json:"corrected"`
			Meaning   string `json:"meaning"`
			Note      string `json:"note"`
		} `json:"corrections"`
	}
	if err := json.Unmarshal([]byte(answer), &raw); err != nil {
		return live.Review{}, fmt.Errorf("decode live review: %w", err)
	}
	review := live.Review{Items: make([]live.ReviewItem, len(s.Items))}
	judged := make([]bool, len(s.Items))
	for i, it := range s.Items {
		review.Items[i] = live.ReviewItem{Item: it, Outcome: live.NotAsked, Direction: string(domain.WordMeaningReading)}
	}
	for _, v := range raw.Items {
		if v.Index < 0 || v.Index >= len(s.Items) || judged[v.Index] {
			continue
		}
		judged[v.Index] = true
		it := &review.Items[v.Index]
		it.Outcome = live.Outcome(v.Outcome)
		if _, known := knownLiveOutcomes[it.Outcome]; !known {
			it.Outcome = live.Unclear
		}
		if v.Direction == "to_meaning" {
			it.Direction = string(domain.WordReadingMeaning)
		}
		it.LearnerSaid = v.LearnerSaid
		word, found := h.catalog.FindWord(it.Item.Key)
		if !found {
			it.Outcome = live.Unclear
			continue
		}
		*it = domain.CheckLiveAttempt(*it, s.Turns, word)
	}
	corrections := make([]learner.Correction, 0, len(raw.Corrections))
	for _, c := range raw.Corrections {
		corrections = append(corrections, learner.Correction{Said: strings.TrimSpace(c.Said), Target: strings.TrimSpace(c.Corrected), Meaning: strings.TrimSpace(c.Meaning), Note: strings.TrimSpace(c.Note)})
	}
	review.Corrections = domain.CheckLiveCorrections(corrections, s.Turns)
	return review, nil
}

var knownLiveOutcomes = map[live.Outcome]struct{}{
	live.NotAsked: {}, live.Correct: {}, live.Hinted: {},
	live.Wrong: {}, live.Revealed: {}, live.Unclear: {},
}

func (h *Handler) handleLiveReviewApply(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.liveReviewAvailable(r.Context(), userID) {
		renderUserError(w, r, http.StatusForbidden, localeText(r, "Voice chat results are not available for this account.", "這個帳號無法使用語音對話結果。"))
		return
	}
	var body struct {
		SessionID int64 `json:"session_id"`
		Items     []int `json:"items"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SessionID <= 0 {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "The results could not be read.", "無法讀取要寫入的結果。"))
		return
	}
	ctx := r.Context()
	session, found, err := h.liveReviews.LiveReviewSession(ctx, userID, body.SessionID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load live review", "error", err)
		renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not load the results. Please try again.", "暫時無法讀取結果，請稍後重試。"))
		return
	}
	if !found || session.Review == nil {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "This conversation has no results to write.", "這段對話沒有可以寫入的結果。"))
		return
	}
	now := time.Now()
	if session.Applied {
		h.renderLiveReview(w, r, h.newLiveReviewView(body.SessionID, session, *session.Review, now))
		return
	}
	if now.Sub(session.StartedAt) > live.ReviewWindow {
		renderUserError(w, r, http.StatusConflict, localeText(r,
			fmt.Sprintf("Results can only be written within %d hours of the conversation.", int(live.ReviewWindow.Hours())),
			fmt.Sprintf("對話結果只能在對話後 %d 小時內寫入。", int(live.ReviewWindow.Hours()))))
		return
	}

	review := live.Review{Items: append([]live.ReviewItem(nil), session.Review.Items...), Corrections: session.Review.Corrections}
	for _, i := range body.Items {
		if i < 0 || i >= len(review.Items) || review.Items[i].Applied {
			continue
		}
		it := &review.Items[i]
		correct, writes := it.Outcome.Writes()
		if !writes {
			continue
		}
		if _, ok := h.catalog.FindWord(it.Item.Key); !ok {
			continue
		}
		attempt := study.AnswerAttempt{ID: "live-" + strconv.FormatInt(body.SessionID, 10) + "-" + strconv.Itoa(i), Picked: it.LearnerSaid}
		if err := h.scheduler.RecordAnswer(ctx, userID, domain.ItemVocab, it.Direction, it.Item.Key, correct, study.InputSpoken, now, attempt); err != nil {
			if webpart.RenderAnswerConflict(w, r, err) {
				return
			}
			slog.ErrorContext(ctx, "failed to record live answer", "error", err, "item_key", it.Item.Key)
			renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not save every result. Please try again.", "有些結果沒有存好，請再試一次。"))
			return
		}
		it.Applied = true
	}
	if _, err := h.liveReviews.ApplyLiveReview(ctx, userID, body.SessionID, review, now); err != nil {
		slog.ErrorContext(ctx, "failed to mark live review applied", "error", err)
	}
	session.Applied = true
	h.renderLiveReview(w, r, h.newLiveReviewView(body.SessionID, session, review, now))
}

func (h *Handler) renderLiveReview(w http.ResponseWriter, r *http.Request, view liveReviewView) {
	if err := h.render(w, r, "live_review", view); err != nil {
		slog.WarnContext(r.Context(), "failed to render live review", "error", err)
	}
}

func validLiveTurns(turns []live.Turn) bool {
	for _, t := range turns {
		if t.Role != "user" && t.Role != "model" {
			return false
		}
	}
	return true
}

func hasLearnerTurn(turns []live.Turn) bool {
	for _, t := range turns {
		if t.Role == "user" && t.Text != "" {
			return true
		}
	}
	return false
}
