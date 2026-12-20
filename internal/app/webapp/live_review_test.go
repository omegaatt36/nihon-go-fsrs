package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

type liveReviewFixture struct {
	h      *Handler
	store  *sqlite.Store
	gemini *fakeGemini
	words  []domain.Word
	id     int64
}

// newLiveReviewFixture records one conversation, started at startedAt, in
// which the coach could quiz three words.
func newLiveReviewFixture(t *testing.T, status int, judgement func([]domain.Word) string, startedAt time.Time) liveReviewFixture {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cat := testutil.Catalog()
	h, err := newHandler(Params{
		Scheduler:    practice.NewScheduler(store),
		Catalog:      cat,
		Allowlist:    NewAllowlist(""),
		DevMode:      true,
		Sessions:     NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey: "secret-key",
		AIUsage:      newFakeAIUsage(),
		LiveSessions: store,
		LiveReviews:  store,
		Corrections:  store,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	words := liveReviewWords(t)
	gemini := newFakeGemini(t, status, geminiTextReply(t, judgement(words)))
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"

	id, err := store.StartLiveSession(context.Background(), 0, startedAt, "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	items := make([]domain.LiveItem, len(words))
	for i, w := range words {
		items[i] = domain.LiveItem{Key: w.ItemKey(), Text: w.Kanji + "（" + w.Kana + "）", Meaning: w.English}
	}
	if err := store.SaveLiveItems(context.Background(), 0, id, items); err != nil {
		t.Fatal(err)
	}
	return liveReviewFixture{h: h, store: store, gemini: gemini, words: words, id: id}
}

func liveReviewWords(t *testing.T) []domain.Word {
	t.Helper()
	var words []domain.Word
	for _, w := range testutil.Words() {
		if w.Level == domain.LevelN5 && w.Kanji != w.Kana && len(words) < 3 {
			words = append(words, w)
		}
	}
	if len(words) < 3 {
		t.Fatal("fixture catalog needs three N5 words with kanji")
	}
	return words
}

// turns is a conversation where the learner says the first word right and
// gets the second wrong; the third is never asked.
func (f liveReviewFixture) turns() []domain.LiveTurn {
	return []domain.LiveTurn{
		{Role: "model", Text: "「" + f.words[0].English + "」は？"},
		{Role: "user", Text: f.words[0].Kana + "です"},
		{Role: "model", Text: "「" + f.words[1].English + "」は？"},
		{Role: "user", Text: "わかりません"},
	}
}

// judgeTurns is what the fake model reports for turns: right, revealed, a
// claim about the third word the transcript does not back, a second verdict
// on the first word and an index that is not listed.
func judgeTurns(words []domain.Word) string {
	return fmt.Sprintf(`{"items":[
		{"index":0,"outcome":"correct","direction":"to_word","learner_said":%q},
		{"index":1,"outcome":"revealed","direction":"to_word","learner_said":"わかりません"},
		{"index":2,"outcome":"correct","direction":"to_word","learner_said":%q},
		{"index":0,"outcome":"wrong","direction":"to_word","learner_said":"わかりません"},
		{"index":9,"outcome":"wrong","direction":"to_word","learner_said":"わかりません"}
	]}`, words[0].Kana, words[2].Kana)
}

func postLiveJSON(handler http.HandlerFunc, target string, body any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := authenticatedTestRequest(http.MethodPost, target, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func (f liveReviewFixture) review(t *testing.T, turns []domain.LiveTurn) *httptest.ResponseRecorder {
	t.Helper()
	return postLiveJSON(f.h.handleLiveReview, "/ui/api/live-review", map[string]any{"session_id": f.id, "turns": turns})
}

func (f liveReviewFixture) apply(t *testing.T, items ...int) *httptest.ResponseRecorder {
	t.Helper()
	return postLiveJSON(f.h.handleLiveReviewApply, "/ui/api/live-review/apply", map[string]any{"session_id": f.id, "items": items})
}

func (f liveReviewFixture) progress(t *testing.T, w domain.Word) []study.Progress {
	t.Helper()
	rows, err := f.store.ItemProgress(context.Background(), 0, domain.ItemVocab, w.ItemKey())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func newJudgedFixture(t *testing.T) liveReviewFixture {
	t.Helper()
	return newLiveReviewFixture(t, http.StatusOK, judgeTurns, time.Now())
}

func emptyJudgement([]domain.Word) string { return "{}" }

func TestLiveReviewJudgesOnlyWhatTheTranscriptBacks(t *testing.T) {
	f := newJudgedFixture(t)
	rec := f.review(t, f.turns())
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	got := decodeEnvelope[liveReviewView](t, rec).Data
	want := map[int]struct {
		outcome         domain.LiveOutcome
		writes, correct bool
	}{
		0: {domain.LiveCorrect, true, true},
		1: {domain.LiveRevealed, true, false},
		2: {domain.LiveUnclear, false, false},
	}
	if len(got.Items) != len(want) {
		t.Fatalf("items = %+v, want %d judged items", got.Items, len(want))
	}
	for _, it := range got.Items {
		w, ok := want[it.Index]
		if !ok || it.Outcome != w.outcome || it.Writes != w.writes || it.Correct != w.correct {
			t.Errorf("item %d = %+v, want %+v", it.Index, it, w)
		}
	}
	if prompt := modelPrompt(t, f.gemini); !bytes.Contains([]byte(prompt), []byte("わかりません")) {
		t.Errorf("the transcript sent with the review did not reach the model: %s", prompt)
	}

	// The review is kept: asking again needs no model and gives the same answer.
	f.h.readingTutor.endpoint = "https://gemini.invalid/broken"
	f.h.readingTutor.client = newFakeGemini(t, http.StatusInternalServerError, "").client
	again := f.review(t, nil)
	if again.Code != http.StatusOK || decodeEnvelope[liveReviewView](t, again).Data.Items[0].Outcome != domain.LiveCorrect {
		t.Errorf("second review: status %d, body %s", again.Code, again.Body.String())
	}
}

func TestLiveReviewOffersCorrectionsTheTranscriptBacks(t *testing.T) {
	judge := func(words []domain.Word) string {
		return `{"items":[],"corrections":[
			{"said":"私は学生ます","corrected":"私は学生です。","meaning":"我是學生。","note":"名詞後面用です。"},
			{"said":"彼は先生です","corrected":"彼は先生です。","meaning":"他是老師。","note":"沒說過的句子"},
			{"said":"わかりません","corrected":"わかりません。","meaning":"我不知道。","note":"沒有要改的地方"},
			{"said":"私は学生ます","corrected":"私は学生です","meaning":"我是學生。","note":"同一句"}
		]}`
	}
	f := newLiveReviewFixture(t, http.StatusOK, judge, time.Now())
	turns := append(f.turns(), domain.LiveTurn{Role: "user", Text: "私は学生ます"})
	rec := f.review(t, turns)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	got := decodeEnvelope[liveReviewView](t, rec).Data
	want := liveCorrectionView{Said: "私は学生ます", Target: "私は学生です。", Meaning: "我是學生。", Note: "名詞後面用です。"}
	if !got.SaveCorrections || len(got.Corrections) != 1 || got.Corrections[0] != want {
		t.Fatalf("corrections = %+v (save %v), want only %+v", got.Corrections, got.SaveCorrections, want)
	}

	// Writing the word results keeps the corrections on offer.
	if rec := f.apply(t); rec.Code != http.StatusOK || len(decodeEnvelope[liveReviewView](t, rec).Data.Corrections) != 1 {
		t.Errorf("apply: status %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestLiveReviewApplyWritesOnlyChosenGradableItems(t *testing.T) {
	f := newJudgedFixture(t)
	if rec := f.review(t, f.turns()); rec.Code != http.StatusOK {
		t.Fatalf("review: status %d", rec.Code)
	}
	rec := f.apply(t, 1, 2, 7)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply: status %d, body %s", rec.Code, rec.Body.String())
	}
	if rows := f.progress(t, f.words[0]); len(rows) != 0 {
		t.Errorf("an item the learner left out was written: %+v", rows)
	}
	missed := f.progress(t, f.words[1])
	if len(missed) != 1 || missed[0].Direction != string(domain.WordMeaningReading) || missed[0].Wrong != 1 {
		t.Errorf("revealed item rows = %+v, want one miss on the meaning-to-word card", missed)
	}
	if rows := f.progress(t, f.words[2]); len(rows) != 0 {
		t.Errorf("an unclear item was written: %+v", rows)
	}

	// Applying again changes nothing, even for an item left out the first time.
	if rec := f.apply(t, 0, 1); rec.Code != http.StatusOK {
		t.Fatalf("second apply: status %d", rec.Code)
	}
	if rows := f.progress(t, f.words[0]); len(rows) != 0 {
		t.Errorf("a second apply wrote %+v", rows)
	}
	if rows := f.progress(t, f.words[1]); len(rows) != 1 || rows[0].Wrong != 1 {
		t.Errorf("a second apply counted the miss again: %+v", rows)
	}
}

func TestLiveReviewApplyRejectsConflictingReceipt(t *testing.T) {
	f := newJudgedFixture(t)
	if rec := f.review(t, f.turns()); rec.Code != http.StatusOK {
		t.Fatalf("review: status %d", rec.Code)
	}
	attempt := study.AnswerAttempt{ID: fmt.Sprintf("live-%d-0", f.id), Picked: "other"}
	if err := f.h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemKana, "forward", "あ", false, study.InputChoice, time.Now(), attempt); err != nil {
		t.Fatal(err)
	}
	if rec := f.apply(t, 0); rec.Code != http.StatusConflict {
		t.Fatalf("apply conflict: status %d", rec.Code)
	}
	if rows := f.progress(t, f.words[0]); len(rows) != 0 {
		t.Fatalf("changed progress: %+v", rows)
	}
}

func TestLiveReviewApplyRecordsARightAnswer(t *testing.T) {
	f := newJudgedFixture(t)
	if rec := f.review(t, f.turns()); rec.Code != http.StatusOK {
		t.Fatalf("review: status %d", rec.Code)
	}
	if rec := f.apply(t, 0); rec.Code != http.StatusOK {
		t.Fatalf("apply: status %d", rec.Code)
	}
	rows := f.progress(t, f.words[0])
	if len(rows) != 1 || rows[0].Correct != 1 || rows[0].Wrong != 0 {
		t.Errorf("rows = %+v, want one right answer", rows)
	}
}

func TestLiveReviewAfterTheWindow(t *testing.T) {
	f := newLiveReviewFixture(t, http.StatusOK, judgeTurns, time.Now().Add(-domain.LiveReviewWindow-time.Minute))
	rec := f.review(t, f.turns())
	got := decodeEnvelope[liveReviewView](t, rec).Data
	if rec.Code != http.StatusOK || !got.Expired || len(got.Items) != 0 || f.gemini.gotBody != nil {
		t.Errorf("status %d, view %+v, model called %v; want an expired, unjudged review", rec.Code, got, f.gemini.gotBody != nil)
	}
	if rec := f.apply(t, 0); rec.Code != http.StatusNotFound {
		t.Errorf("apply without a review: status %d, want 404", rec.Code)
	}
}

func TestLiveReviewModelFailureCanBeRetried(t *testing.T) {
	f := newLiveReviewFixture(t, http.StatusInternalServerError, emptyJudgement, time.Now())
	if rec := f.review(t, f.turns()); rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", rec.Code)
	}
	session, _, err := f.store.LiveReviewSession(context.Background(), 0, f.id)
	if err != nil || session.Review != nil {
		t.Errorf("a failed review was stored: %+v, err %v", session.Review, err)
	}
}

func TestLiveReviewOnlyForTheOwner(t *testing.T) {
	f := newJudgedFixture(t)
	other, err := f.store.StartLiveSession(context.Background(), 99, time.Now(), "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	rec := postLiveJSON(f.h.handleLiveReview, "/ui/api/live-review", map[string]any{"session_id": other, "turns": f.turns()})
	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

func TestLiveItemsKeepsOnlyVocabulary(t *testing.T) {
	got := liveItems(practice.Digest{Items: []practice.DigestItem{
		{Kind: domain.ItemVocab, Key: "水\tみず", Text: "水（みず）", Meaning: "water"},
		{Kind: domain.ItemKana, Key: "あ", Text: "あ・ア"},
		{Kind: domain.ItemVerb, Key: "食べる\tたべる", Text: "食べる（たべる）"},
	}})
	if len(got) != 1 || got[0].Key != "水\tみず" {
		t.Errorf("items = %+v, want the vocabulary item only", got)
	}
}
