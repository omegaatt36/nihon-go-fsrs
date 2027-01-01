package webapp

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func mintLiveToken(t *testing.T, h *Handler, mission string) liveTokenResponse {
	t.Helper()
	rec := postLiveJSON(h.handleLiveToken, "/ui/api/live-token?mission="+mission, nil)
	var token liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &token); err != nil || token.Token == "" {
		t.Fatalf("live token: status %d, %v: %s", rec.Code, err, rec.Body)
	}
	return token
}

func TestVoiceChatPractisesCourseWords(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindSentence)
	h.devMode = true
	h.liveSessions, h.liveReviews = store, store
	importEnglishCourse(t, h)
	for _, answered := range []struct {
		kind           study.ItemKind
		direction, key string
	}{
		{drill.KindLessonWord, drill.LessonWordRecall, "station"},
		{drill.KindLessonWord, drill.LessonWordRecall, "teacher"},
		{drill.KindSentence, drill.SentenceCompose, "I am a student."},
	} {
		if err := h.scheduler.RecordAnswer(t.Context(), 0, answered.kind, answered.direction, answered.key, false, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	h.ai = testAI(t, newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/abc123"}`), newFakeAIUsage(), nil)
	token := mintLiveToken(t, h, "")
	for _, want := range []string{"English speaking coach", "station = 車站", "teacher = 老師", "I am a student."} {
		if !strings.Contains(token.SystemInstruction, want) {
			t.Errorf("instruction lacks %q:\n%s", want, token.SystemInstruction)
		}
	}
	if !token.Review {
		t.Fatal("the conversation offers no results")
	}

	session, _, err := store.LiveReviewSession(t.Context(), 0, token.SessionID)
	if err != nil || len(session.Items) != 2 {
		t.Fatalf("items = %+v (err %v), want the two words", session.Items, err)
	}
	judged := `{"items":[
		{"index":0,"outcome":"correct","direction":"to_word","learner_said":"` + session.Items[0].Text + `"},
		{"index":1,"outcome":"correct","direction":"to_word","learner_said":"I forgot"}],
		"corrections":[{"said":"I am go to there","corrected":"I am going there.","meaning":"我正要去那裡。","note":"用現在進行式。"}]}`
	h.ai = testAI(t, newFakeGemini(t, http.StatusOK, geminiTextReply(t, judged)), newFakeAIUsage(), nil)
	turns := []live.Turn{{Role: "user", Text: "It's a " + session.Items[0].Text + "."}, {Role: "user", Text: "I forgot. I am go to there."}}
	review := decodeEnvelope[liveReviewView](t, postLiveJSON(h.handleLiveReview, "/ui/api/live-review", map[string]any{"session_id": token.SessionID, "turns": turns})).Data
	if len(review.Items) != 2 || review.Items[0].Outcome != live.Correct || review.Items[1].Outcome != live.Unclear || len(review.Corrections) != 1 {
		t.Fatalf("review = %+v, want one word right, one unclear and a correction", review)
	}
	applied := decodeEnvelope[liveReviewView](t, postLiveJSON(h.handleLiveReviewApply, "/ui/api/live-review/apply", map[string]any{"session_id": token.SessionID, "items": []int{0, 1}})).Data
	if !applied.Items[0].Applied || applied.Items[1].Applied {
		t.Fatalf("applied = %+v, want only the right answer counted", applied.Items)
	}
	p, found, err := store.Get(t.Context(), 0, drill.KindLessonWord, drill.LessonWordRecall, session.Items[0].Key)
	if err != nil || !found || p.Wrong != 1 {
		t.Errorf("progress = %+v (err %v), want the spoken answer on the word's own card", p, err)
	}
}

func TestVoiceChatMissionWithoutTargets(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord)
	h.devMode, h.liveSessions = true, store
	h.ai = testAI(t, newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/abc123"}`), newFakeAIUsage(), nil)
	page := decodeEnvelope[struct {
		Missions []struct {
			ID, Pattern string
			Targets     []any
		}
	}](t, serve(t, h.handleLivePage, "/ui/api/live", nil)).Data
	if len(page.Missions) == 0 || page.Missions[0].Pattern != "" || len(page.Missions[0].Targets) != 0 {
		t.Fatalf("missions = %+v, want scenes without words or a pattern", page.Missions)
	}
	token := mintLiveToken(t, h, "cafe")
	if !strings.HasPrefix(token.SystemInstruction, live.MissionPrefix+"cafe\nRun a short spoken English role-play.") || strings.Contains(token.SystemInstruction, "pattern") {
		t.Errorf("instruction = %q, want the English scene and no pattern", token.SystemInstruction)
	}
}
