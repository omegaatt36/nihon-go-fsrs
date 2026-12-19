package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestRequestLocaleAndErrorMessages(t *testing.T) {
	reqZH := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
	if got := requestLocale(reqZH); got != "zh-TW" {
		t.Fatalf("default requestLocale = %q, want zh-TW", got)
	}
	reqEN := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
	reqEN.Header.Set("X-Nihongo-Locale", "en")
	if got := requestLocale(reqEN); got != "en" {
		t.Fatalf("en requestLocale = %q, want en", got)
	}

	h := newTestHandler(t)
	examReq := httptest.NewRequest(http.MethodGet, "/ui/api/exam-plan?set=bad&date=bad&minutes=0", nil)
	examReq.Header.Set("X-Nihongo-Locale", "en")
	signIn(h, examReq, 0)
	examRec := httptest.NewRecorder()
	h.handleExamPlan(examRec, examReq)
	examView := decodeEnvelope[examPlanView](t, examRec).Data
	if !strings.Contains(examView.Error, "Choose N5–N1") {
		t.Fatalf("exam plan EN error = %q", examView.Error)
	}

	remH, _ := newReminderTestHandler(t)
	form := url.Values{"time": {"bad"}, "timezone": {"UTC"}}
	remReq := httptest.NewRequest(http.MethodPost, "/ui/api/reminder", strings.NewReader(form.Encode()))
	remReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	remReq.Header.Set("X-Nihongo-Locale", "en")
	signIn(remH, remReq, 0)
	remRec := httptest.NewRecorder()
	remH.handleReminderSettingsSave(remRec, remReq)
	remView := decodeEnvelope[reminderSettingsView](t, remRec).Data
	if !strings.Contains(remView.Error, "HH:MM") || strings.Contains(remView.Error, "時間格式") {
		t.Fatalf("reminder EN error = %q", remView.Error)
	}

	readReq := httptest.NewRequest(http.MethodGet, "/ui/api/reading?source=unknown", nil)
	readReq.Header.Set("X-Nihongo-Locale", "en")
	signIn(h, readReq, 0)
	readRec := httptest.NewRecorder()
	h.handleReading(readRec, readReq)
	if readRec.Code != http.StatusBadRequest {
		t.Fatalf("unknown reading source status = %d", readRec.Code)
	}
	var errPayload struct {
		Error      string `json:"error"`
		UserFacing bool   `json:"user_facing"`
	}
	if err := json.Unmarshal(readRec.Body.Bytes(), &errPayload); err != nil {
		t.Fatal(err)
	}
	if !errPayload.UserFacing || errPayload.Error != "Unknown reading source." {
		t.Fatalf("reading error payload = %+v", errPayload)
	}
}

func TestLiveSystemInstructionEnglishLocale(t *testing.T) {
	got := japaneseCoach(practice.Digest{
		Day:    "2026-12-14",
		Streak: 5,
		Due:    3,
		Items: []practice.DigestItem{
			{Kind: domain.ItemVocab, Text: "食べる（たべる）", Meaning: "to eat", Correct: 2, Wrong: 1, Learning: true},
		},
	}, "en")
	for _, want := range []string{
		"You are my Japanese speaking coach.",
		"Today (2026-12-14) study log: 5-day streak, 3 items currently due for review.",
		"- [Vocabulary] 食べる（たべる） = to eat",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("EN instruction missing %q:\n%s", want, got)
		}
	}
}

func TestAdditiveLocalizationKeysInPayloads(t *testing.T) {
	h := newTestHandlerWithDB(t)
	statsRec := serve(t, h.handleStats, "/ui/api/stats", nil)
	stats := decodeEnvelope[statsView](t, statsRec).Data
	if len(stats.Sections) == 0 || stats.Sections[0].Kind != domain.ItemKana {
		t.Fatalf("stats section missing Kind: %+v", stats.Sections)
	}

	reviewRec := serve(t, h.handleReview, "/ui/api/review", nil)
	review := decodeEnvelope[reviewView](t, reviewRec).Data
	if len(review.Sections) == 0 || review.Sections[0].Kind != domain.ItemKana {
		t.Fatalf("review section missing Kind: %+v", review.Sections)
	}

	rows := verbFormRows("食べる", "たべる", domain.VerbIchidan, domain.FormTe)
	if len(rows) == 0 || rows[0].Key != string(domain.FormMasu) {
		t.Fatalf("verbFormRows missing Key: %+v", rows)
	}

	adjRows := adjectiveFormRows("しずか", domain.AdjNa, domain.AdjPast)
	if len(adjRows) == 0 || adjRows[0].Key != string(domain.AdjNegative) {
		t.Fatalf("adjectiveFormRows missing Key: %+v", adjRows)
	}

	bRows := browseItemProgressRows([]study.Progress{{Direction: string(domain.WordReadingMeaning), DueAt: time.Now()}}, time.Now())
	if len(bRows) != 1 || bRows[0].DirectionKey != string(domain.WordReadingMeaning) {
		t.Fatalf("browseItemProgressRows missing DirectionKey: %+v", bRows)
	}
}
