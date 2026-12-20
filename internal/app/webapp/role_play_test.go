package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

const rolePlayModelReply = `{"reply":"いらっしゃいませ。ごちゅうもんは？","reading":"いらっしゃいませ。ごちゅうもんは？","translation":"歡迎光臨。請問要點什麼？",
	"corrected":"コーヒーをください。","corrected_translation":"請給我咖啡。","feedback":"「を」比「が」自然。",
	"hints":[{"japanese":"コーヒーをください。","reading":"こーひーをください。","meaning":"請給我咖啡。"},{"japanese":"","reading":"","meaning":""},
	{"japanese":"おちゃをください。","reading":"おちゃをください。","meaning":"請給我茶。"},{"japanese":"みずをください。","reading":"みずをください。","meaning":"請給我水。"},
	{"japanese":"ジュースをください。","reading":"じゅーすをください。","meaning":"請給我果汁。"}],
	"goal_met":false}`

func newRolePlayTestHandler(t *testing.T, status int, reply string, limit int) (*Handler, *fakeGemini, *fakeAIUsage) {
	t.Helper()
	usage := newFakeAIUsage()
	h, err := newHandler(Params{
		Catalog:       testutil.Catalog(),
		Allowlist:     NewAllowlist(""),
		DevMode:       true,
		Sessions:      NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey:  "secret-key",
		AIUsage:       usage,
		AIDailyLimits: map[domain.AIFeature]int{domain.AIRolePlay: limit},
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	gemini := newFakeGemini(t, status, geminiTextReply(t, reply))
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	return h, gemini, usage
}

func postRolePlay(h *Handler, req rolePlayRequest) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(req)
	r := authenticatedTestRequest(http.MethodPost, "/ui/api/role-play/turn", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleRolePlayTurn(rec, r)
	return rec
}

// rolePlayLines is a scene in which the learner has spoken n times.
func rolePlayLines(n int) []domain.RolePlayLine {
	lines := []domain.RolePlayLine{{Role: domain.RolePlayPartner, Text: "いらっしゃいませ。"}}
	for range n {
		lines = append(lines, domain.RolePlayLine{Role: domain.RolePlayLearner, Text: "コーヒーがください。"}, domain.RolePlayLine{Role: domain.RolePlayPartner, Text: "はい。"})
	}
	return lines
}

func TestRolePlayTurnReturnsThePartnersLine(t *testing.T) {
	h, gemini, usage := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe", Lines: rolePlayLines(0), Message: "コーヒーがください。"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	got := decodeEnvelope[rolePlayTurnView](t, rec).Data
	if got.Reply != "いらっしゃいませ。ごちゅうもんは？" || got.Corrected != "コーヒーをください。" || got.CorrectedTranslation != "請給我咖啡。" || got.Feedback == "" {
		t.Errorf("view = %+v", got)
	}
	if len(got.Hints) != maxRolePlayHints || got.Hints[1].Japanese != "おちゃをください。" {
		t.Errorf("hints = %+v, want the first %d non-empty ones", got.Hints, maxRolePlayHints)
	}
	if got.TurnsLeft != domain.RolePlayMaxLearnerTurns-1 || got.Ended {
		t.Errorf("turns left %d, ended %v", got.TurnsLeft, got.Ended)
	}
	if gemini.gotKey != "secret-key" || strings.Contains(rec.Body.String(), "secret-key") {
		t.Error("the API key must reach Gemini and stay out of the response")
	}
	prompt := modelPrompt(t, gemini)
	for _, want := range []string{"a friendly café clerk", "コーヒーがください。", `"LastTurn":false`} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt %s lacks %q", prompt, want)
		}
	}
	if usage.total(domain.AIRolePlay) != 1 {
		t.Errorf("quota used %d times, want 1", usage.total(domain.AIRolePlay))
	}
}

func TestRolePlayOpeningHasNoFeedback(t *testing.T) {
	h, gemini, _ := newRolePlayTestHandler(t, http.StatusOK, strings.Replace(rolePlayModelReply, `"goal_met":false`, `"goal_met":true`, 1), 120)
	rec := postRolePlay(h, rolePlayRequest{Scenario: "train"})
	got := decodeEnvelope[rolePlayTurnView](t, rec).Data
	if rec.Code != http.StatusOK || got.Corrected != "" || got.CorrectedTranslation != "" || got.Feedback != "" || got.GoalMet || got.Ended {
		t.Errorf("status %d, view %+v: an opening corrects nothing and finishes nothing", rec.Code, got)
	}
	if prompt := modelPrompt(t, gemini); !strings.Contains(prompt, `"Lines":[]`) || !strings.Contains(prompt, "station attendant") {
		t.Errorf("opening prompt = %s", prompt)
	}
}

func TestRolePlayLastTurnEndsTheScene(t *testing.T) {
	h, gemini, _ := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe", Lines: rolePlayLines(domain.RolePlayMaxLearnerTurns - 1), Message: "ありがとう。"})
	got := decodeEnvelope[rolePlayTurnView](t, rec).Data
	if rec.Code != http.StatusOK || !got.Ended || got.TurnsLeft != 0 || len(got.Hints) != 0 {
		t.Errorf("status %d, view %+v, want an ended scene without hints", rec.Code, got)
	}
	if !strings.Contains(modelPrompt(t, gemini), `"LastTurn":true`) {
		t.Error("the model was not told this is the last turn")
	}
}

func TestRolePlayRejectsBadScenes(t *testing.T) {
	tests := []struct {
		name string
		req  rolePlayRequest
	}{
		{"unknown scenario", rolePlayRequest{Scenario: "space"}},
		{"history without a message", rolePlayRequest{Scenario: "cafe", Lines: rolePlayLines(1)}},
		{"message without history", rolePlayRequest{Scenario: "cafe", Message: "こんにちは"}},
		{"too many turns", rolePlayRequest{Scenario: "cafe", Lines: rolePlayLines(domain.RolePlayMaxLearnerTurns), Message: "はい"}},
		{"long message", rolePlayRequest{Scenario: "cafe", Lines: rolePlayLines(0), Message: strings.Repeat("あ", domain.RolePlayMaxLineRunes+1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, gemini, usage := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
			if rec := postRolePlay(h, tt.req); rec.Code != http.StatusBadRequest {
				t.Errorf("status %d, want 400", rec.Code)
			}
			if gemini.gotBody != nil || usage.total(domain.AIRolePlay) != 0 {
				t.Error("a rejected scene reached the model or used quota")
			}
		})
	}
}

func TestRolePlayModelFailureReturnsTheQuota(t *testing.T) {
	tests := []struct {
		name   string
		status int
		reply  string
	}{
		{"upstream error", http.StatusInternalServerError, ""},
		{"empty reply", http.StatusOK, `{"reply":" "}`},
		{"not json", http.StatusOK, "いらっしゃいませ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, usage := newRolePlayTestHandler(t, tt.status, tt.reply, 120)
			if rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe"}); rec.Code != http.StatusBadGateway {
				t.Errorf("status %d, want 502", rec.Code)
			}
			if got := usage.total(domain.AIRolePlay); got != 0 {
				t.Errorf("quota used %d times after a failure", got)
			}
		})
	}
}

func TestRolePlayDailyLimit(t *testing.T) {
	h, _, _ := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 1)
	if rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe"}); rec.Code != http.StatusOK {
		t.Fatalf("first: status %d", rec.Code)
	}
	if rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("second: status %d, want 429", rec.Code)
	}
}

func TestRolePlayPageListsScenes(t *testing.T) {
	h, _, _ := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	rec := httptest.NewRecorder()
	h.handleRolePlayPage(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/role-play", nil))
	got := decodeEnvelope[rolePlayPageView](t, rec).Data
	if rec.Code != http.StatusOK || len(got.Scenarios) != len(domain.RolePlayScenarios()) || got.MaxTurns != domain.RolePlayMaxLearnerTurns {
		t.Errorf("status %d, view %+v", rec.Code, got)
	}

	off, _, _ := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 0)
	rec = httptest.NewRecorder()
	off.handleRolePlayPage(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/role-play", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("with a zero limit: status %d, want 403", rec.Code)
	}
}

func TestRolePlayFurigana(t *testing.T) {
	reply := `{"reply":"私は田中です。","reading":"わたしはたなかです。","translation":"我是田中。","corrected":"","feedback":"",
		"hints":[{"japanese":"学生です。","reading":"がくせいです。","meaning":"我是學生。"},{"japanese":"先生です。","reading":"せんせい","meaning":"我是老師。"}],"goal_met":false}`
	h, _, _ := newRolePlayTestHandler(t, http.StatusOK, reply, 120)
	got := decodeEnvelope[rolePlayTurnView](t, postRolePlay(h, rolePlayRequest{Scenario: "cafe"})).Data
	want := []domain.RubySegment{{Text: "私", Reading: "わたし"}, {Text: "は"}, {Text: "田中", Reading: "たなか"}, {Text: "です。"}}
	if !reflect.DeepEqual(got.Furigana, want) {
		t.Errorf("furigana = %+v, want %+v", got.Furigana, want)
	}
	if len(got.Hints) != 2 || got.Hints[0].Furigana == nil || got.Hints[1].Furigana != nil {
		t.Errorf("hints = %+v, want furigana on the first and none on the reading that does not fit", got.Hints)
	}
}

func TestRolePlayPromptCarriesTheLessonVocabulary(t *testing.T) {
	scene, _ := domain.FindRolePlayScenario("cafe")
	vocabulary := &rolePlayVocabulary{LessonWords: []string{"学生(がくせい)"}, LessonExamples: []string{"私は学生です。"}, KnownWords: []string{"私(わたし)"}}
	tests := []struct {
		name       string
		vocabulary *rolePlayVocabulary
		want       []string
		absent     []string
	}{
		{"with a textbook", vocabulary, []string{`"LessonWords":["学生(がくせい)"]`, `"LessonExamples":["私は学生です。"]`, `"KnownWords":["私(わたし)"]`}, nil},
		{"without one", nil, nil, []string{"Vocabulary"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prompt, err := rolePlayPrompt(scene, rolePlayRequest{Scenario: "cafe"}, tt.vocabulary, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(prompt, want) {
					t.Errorf("prompt %s lacks %s", prompt, want)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(prompt, absent) {
					t.Errorf("prompt %s has %s", prompt, absent)
				}
			}
		})
	}
}

func TestRolePlayUnknownCourse(t *testing.T) {
	h, gemini, usage := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	if rec := postRolePlay(h, rolePlayRequest{Scenario: "cafe", Course: 9}); rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
	if gemini.gotBody != nil || usage.total(domain.AIRolePlay) != 0 {
		t.Error("a missing textbook must not reach Gemini or use the quota")
	}
}

func TestCourseVocabulary(t *testing.T) {
	c := domain.Course{CurrentLesson: 2, Lessons: []domain.CourseLesson{
		{Number: 1, Entries: []domain.CourseEntry{{Word: "私", Reading: "わたし", ItemKey: "私\tわたし"}}},
		{
			Number: 2, Entries: []domain.CourseEntry{{Word: "学生", Reading: "がくせい", ItemKey: "学生\tがくせい"}, {Word: "ピアノ", Meaning: "鋼琴"}},
			Examples: []domain.CourseExample{{Target: "私は学生です。"}},
		},
		{Number: 3, Entries: []domain.CourseEntry{{Word: "先生", Reading: "せんせい", ItemKey: "先生\tせんせい"}}},
	}}
	p := progress.Words{
		Introduced: map[string]struct{}{"本\tほん": {}, "学生\tがくせい": {}},
		Learned:    map[string]struct{}{"水\tみず": {}},
		Marks:      map[string]string{"猫\tねこ": domain.MarkKnown, "犬\tいぬ": domain.MarkWeak},
	}
	got := courseVocabulary(c, p)
	want := rolePlayVocabulary{
		LessonWords:    []string{"学生(がくせい)", "ピアノ"},
		LessonExamples: []string{"私は学生です。"},
		KnownWords:     []string{"私(わたし)", "本(ほん)", "水(みず)", "猫(ねこ)"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("vocabulary = %+v, want %+v", got, want)
	}
}

// withDialogueCourse gives h a store holding one textbook whose reached
// lesson has the dialogue lines, and returns the course's ID.
func withDialogueCourse(t *testing.T, h *Handler, dialogue []domain.CourseLine) int64 {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	h.courses = store
	c := domain.Course{Title: "練習帳", CurrentLesson: 1, Lessons: []domain.CourseLesson{{
		Number:   1,
		Entries:  []domain.CourseEntry{{Word: "学生", Reading: "がくせい", ItemKey: "学生\tがくせい"}},
		Dialogue: dialogue,
	}}}
	id, err := store.SaveCourse(context.Background(), 0, c, true)
	if err != nil {
		t.Fatalf("SaveCourse: %v", err)
	}
	return id
}

func TestRolePlayLessonDialogueScene(t *testing.T) {
	h, gemini, usage := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	id := withDialogueCourse(t, h, []domain.CourseLine{{Speaker: "A", Target: "学生ですか。"}, {Speaker: "B", Target: "はい、学生です。"}, {Target: "そうですか。"}})

	rec := httptest.NewRecorder()
	h.handleRolePlayPage(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/role-play?scene=lesson_dialogue", nil))
	page := decodeEnvelope[rolePlayPageView](t, rec).Data
	if page.Start != domain.LessonDialogueScene || len(page.Courses) != 1 || !page.Courses[0].Dialogue {
		t.Errorf("page = %+v, want the dialogue scene to start and the course to offer it", page)
	}

	if rec := postRolePlay(h, rolePlayRequest{Scenario: domain.LessonDialogueScene, Course: id}); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	config := gemini.gotBody["generationConfig"].(map[string]any)
	if config["maxOutputTokens"] != float64(4096) {
		t.Errorf("dialogue maxOutputTokens = %v, want 4096", config["maxOutputTokens"])
	}
	prompt := modelPrompt(t, gemini)
	if !strings.Contains(prompt, `"LessonDialogue":["A: 学生ですか。","B: はい、学生です。","そうですか。"]`) || !strings.Contains(prompt, "Vocabulary.LessonDialogue") {
		t.Errorf("prompt lacks the dialogue or the scene that replays it: %s", prompt)
	}
	if usage.total(domain.AIRolePlay) != 1 {
		t.Errorf("counted %d scenes, want 1", usage.total(domain.AIRolePlay))
	}
}

func TestRolePlayLessonDialogueNeedsADialogue(t *testing.T) {
	tests := []struct {
		name     string
		dialogue []domain.CourseLine
		course   bool
		want     int
	}{
		{"without a textbook", nil, false, http.StatusBadRequest},
		{"one line only", []domain.CourseLine{{Target: "こんにちは。"}}, true, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, gemini, usage := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
			req := rolePlayRequest{Scenario: domain.LessonDialogueScene}
			if tt.course {
				req.Course = withDialogueCourse(t, h, tt.dialogue)
			}
			if rec := postRolePlay(h, req); rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if gemini.gotBody != nil || usage.total(domain.AIRolePlay) != 0 {
				t.Error("a scene with no dialogue must not reach Gemini or use the quota")
			}
		})
	}
}

func TestRolePlayWeakWordsScene(t *testing.T) {
	h, gemini, _ := newRolePlayTestHandler(t, http.StatusOK, rolePlayModelReply, 120)
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Mark(context.Background(), 0, "水\tみず", domain.MarkWeak); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	h.live.digester = practice.NewDigester(practice.NewScheduler(store), testutil.Catalog().Words, domain.All)

	rec := httptest.NewRecorder()
	h.handleRolePlayPage(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/role-play?scene=weak_words", nil))
	page := decodeEnvelope[rolePlayPageView](t, rec).Data
	if want := []rolePlayTarget{{Key: "水\tみず", Text: "水（みず）"}}; !reflect.DeepEqual(page.WeakWords, want) || page.Start != domain.WeakWordsScene {
		t.Fatalf("weak words %+v, start %q, want %+v starting the scene", page.WeakWords, page.Start, want)
	}

	got := decodeEnvelope[rolePlayTurnView](t, postRolePlay(h, rolePlayRequest{Scenario: domain.WeakWordsScene, Targets: []string{"水\tみず", "本\tほん"}, Lines: rolePlayLines(0), Message: "お水をください。"})).Data
	if !reflect.DeepEqual(got.UsedTargets, []string{"水\tみず"}) {
		t.Errorf("used targets = %q, want only 水", got.UsedTargets)
	}
	prompt := modelPrompt(t, gemini)
	for _, want := range []string{`"TargetWords":["水(みず) = water","本(ほん) = book"]`, "words in TargetWords"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt %s lacks %s", prompt, want)
		}
	}

	for name, targets := range map[string][]string{"no targets": nil, "an unknown word": {"猫\tねこ"}, "too many": {"水\tみず", "水\tみず", "水\tみず", "水\tみず", "水\tみず", "水\tみず"}} {
		if rec := postRolePlay(h, rolePlayRequest{Scenario: domain.WeakWordsScene, Targets: targets}); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
	if got := decodeEnvelope[rolePlayTurnView](t, postRolePlay(h, rolePlayRequest{Scenario: "cafe", Targets: []string{"水\tみず"}, Lines: rolePlayLines(0), Message: "水をください。"})).Data; got.UsedTargets != nil {
		t.Errorf("a fixed scene reported targets %q", got.UsedTargets)
	}
}
