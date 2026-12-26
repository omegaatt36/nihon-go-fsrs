package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// englishForMandarin is the second study language the upstream plan tests
// with: English taught to Mandarin speakers, with IPA readings and no
// Japanese course rules.
var englishForMandarin = domain.StudyLanguage{
	Target:           "en",
	Name:             "English",
	LearnerLanguages: []string{"zh-TW"},
	Reading:          domain.ReadingIPA,
	SpeechVoice:      "en-US",
	Tutor:            map[string]domain.TutorInstructions{"zh-TW": englishTutorZH},
}

// englishTutorZH is a stand-in for what an English app would tell the model.
var englishTutorZH = domain.TutorInstructions{
	Explain:      "你是英文老師，用正體中文說明學習者答錯的英文題目。",
	Mnemonic:     "你是英文老師，用正體中文幫學習者記住一個英文單字。",
	ReadingTutor: "你是英文閱讀老師，用正體中文回答關於選句的問題。",
	LiveCoach:    "You are my English speaking coach. Explain in Traditional Chinese (Taiwan).\n",
	LiveMission: func(s domain.RolePlayScenario) string {
		return "Run a short spoken English role-play. You are " + s.Partner + ".\n"
	},
	LiveReview: "You check a recorded English speaking practice. Write meaning and note in Traditional Chinese as used in Taiwan.",
	RolePlay:   "You play a character in a short English conversation. Write translations in Traditional Chinese as used in Taiwan.",
}

// The words and sentences are written for this test and belong to no
// textbook. verb_forms names an English form, which the Japanese course rules
// would reject.
const englishCourseJSON = `{"book":"Everyday English","lesson":1,"title":"Meeting people","verb_forms":["past"],
 "words":[
  {"ja":"student","kana":"ˈstuː.dənt","zh":"學生","pos":"noun"},
  {"ja":"teacher","kana":"ˈtiː.tʃɚ","zh":"老師","pos":"noun"},
  {"ja":"station","kana":"ˈsteɪ.ʃən","zh":"車站","pos":"noun"},
  {"ja":"coffee","kana":"ˈkɑː.fi","zh":"咖啡","pos":"noun"}],
 "examples":[
  {"ja":"I am a student.","zh":"我是學生。"},
  {"ja":"She is my teacher.","zh":"她是我的老師。"},
  {"ja":"Where is the station?","zh":"車站在哪裡？"},
  {"ja":"I drink coffee every morning.","zh":"我每天早上喝咖啡。"},
  {"ja":"This is my book.","zh":"這是我的書。"}],
 "dialogue":[
  {"speaker":"Amy","ja":"Hi, I'm Amy.","zh":"嗨，我是 Amy。"},
  {"speaker":"Ben","ja":"Nice to meet you, Amy.","zh":"很高興認識你，Amy。"}]}`

// The same course import, sentence drill, corrections and review queue serve
// an English course for Mandarin speakers without changes to the scheduler or
// the store.
func TestEnglishCourseRunsOnTheSharedCore(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)

	boot := httptest.NewRecorder()
	h.handleBootstrap(boot, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
	if lang := decodeEnvelope[struct{ Language studyLanguageView }](t, boot).Data.Language; lang.Target != "en" || lang.SpeechVoice != "en-US" || lang.Reading != domain.ReadingIPA {
		t.Fatalf("bootstrap language = %+v, want English with IPA", lang)
	}

	for _, locale := range []string{"", "en"} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-Nihongo-Locale", locale)
		if got := h.tutor(r); got.Explain != englishTutorZH.Explain || got.RolePlay != englishTutorZH.RolePlay {
			t.Fatalf("tutor for locale %q = %+v, want the English course's instructions for Mandarin speakers", locale, got)
		}
	}

	if got := suggestCardTool(h).Description; !strings.Contains(got, "English sentence") || strings.Contains(got, "Japanese") {
		t.Errorf("assistant tool description = %q, want it to name English", got)
	}

	imported := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {englishCourseJSON}}))
	if imported.View != "course" || len(imported.Data.Lessons) != 1 {
		t.Fatalf("import = %s %+v, want the English lesson stored", imported.View, imported.Data)
	}
	course := strconv.FormatInt(imported.Data.ID, 10)

	asked := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=sentence&course="+course+"&lesson=1", nil))
	if asked.View != "sentence_quiz" || len(asked.Data.Options) != 4 || !slices.Contains(asked.Data.Options, asked.Data.Answer) {
		t.Fatalf("question = %s %+v, want four English sentences to choose from", asked.View, asked.Data)
	}
	answer := url.Values{"kind": {"sentence"}, "key": {asked.Data.ItemKey}, "picked": {asked.Data.Answer}}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data; !got.Correct || got.Prompt != asked.Data.Prompt {
		t.Fatalf("answer = %+v, want the English sentence scored correct", got)
	}
	if _, found, err := store.Get(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, asked.Data.Answer); err != nil || !found {
		t.Fatalf("progress for %q: found = %v (err %v), want the answer stored under its English text", asked.Data.Answer, found, err)
	}

	saveCorrection(t, h, "I has a question.", "I have a question.", "我有一個問題。")
	seedDueProgress(t, store, domain.ItemSentence, domain.SentenceCompose, "I have a question.")
	due := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.View != "sentence_quiz" || due.Data.Answer != "I have a question." || !due.Data.FromDueQueue || !slices.Contains(due.Data.Options, "I has a question.") {
		t.Fatalf("due = %s %+v, want the saved correction with the learner's own line as an option", due.View, due.Data)
	}
	review := url.Values{"kind": {"sentence"}, "key": {due.Data.ItemKey}, "picked": {due.Data.Answer}, "due": {"1"}}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", review)).Data; !got.Correct || got.Prompt != "我有一個問題。" {
		t.Errorf("review answer = %+v, want the correction answered from the queue", got)
	}
}

// The Japanese course rules still apply to the Japanese app.
func TestJapaneseAppRejectsUnknownCourseForms(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	rec := serveStatus(h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {englishCourseJSON}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want the English verb form rejected by the Japanese rules", rec.Code)
	}
}

// An English app offers only the drills that fit English, so the pages list
// only those and every other kind falls back to the first of them.
func TestEnglishAppOffersOnlyItsDrills(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)
	imported := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {englishCourseJSON}}))
	if imported.View != "course" {
		t.Fatalf("import = %s, want the English lesson stored", imported.View)
	}

	home := getHome(t, h)
	if len(home.Cards) != 1 || home.Cards[0].Kind != domain.ItemSentence {
		t.Errorf("home cards = %+v, want the sentence drill alone", home.Cards)
	}
	if got := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kana", nil)); got.View != "sentence_quiz" {
		t.Errorf("kind=kana serves %s, want the sentence drill", got.View)
	}
	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	if len(review.Sections) != 1 || review.Sections[0].Kind != domain.ItemSentence {
		t.Errorf("review sections = %+v, want the sentence drill alone", review.Sections)
	}
	if _, ok := h.parseKind(string(domain.ItemKana)); ok {
		t.Error("parseKind accepts kana, which this server does not offer")
	}
}

// importEnglishCourse stores englishCourseJSON and returns its course ID.
func importEnglishCourse(t *testing.T, h *Handler) string {
	t.Helper()
	imported := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {englishCourseJSON}}))
	if imported.View != "course" {
		t.Fatalf("import = %s, want the English lesson stored", imported.View)
	}
	return strconv.FormatInt(imported.Data.ID, 10)
}

// When the response to an English answer is lost and the app sends it again
// with the same request ID, the shared store records it once; the ID cannot
// carry a different answer.
func TestEnglishAnswerRetryAfterLostResponse(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)
	course := importEnglishCourse(t, h)
	asked := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=sentence&course="+course+"&lesson=1", nil)).Data
	wrong := slices.IndexFunc(asked.Options, func(option string) bool { return option != asked.Answer })
	answer := url.Values{"kind": {"sentence"}, "key": {asked.ItemKey}, "picked": {asked.Options[wrong]}, "request_id": {"lost-response"}}

	first := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data
	saved, _, err := store.Get(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, asked.ItemKey)
	if err != nil || first.Correct || saved.Wrong != 1 {
		t.Fatalf("first answer = %+v, progress %+v (err %v), want one recorded miss", first, saved, err)
	}

	replay := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data
	if replay.Correct != first.Correct || replay.Answer != first.Answer {
		t.Errorf("retried answer = %+v, want the first result %+v", replay, first)
	}
	again, _, err := store.Get(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, asked.ItemKey)
	if err != nil || again != saved {
		t.Errorf("retry changed progress: %+v, want %+v (err %v)", again, saved, err)
	}
	history, err := store.AnswersSince(t.Context(), 0, time.Now().Add(-time.Minute))
	if err != nil || len(history) != 1 {
		t.Errorf("history = %+v (err %v), want the answer once", history, err)
	}

	answer.Set("picked", asked.Answer)
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", answer); rec.Code != http.StatusConflict {
		t.Errorf("another answer under the same ID: status %d, want 409", rec.Code)
	}
}

// A saved English correction is scheduled like any card: once answered, it
// waits until its due time and then comes back through the review queue.
func TestEnglishCorrectionBecomesDue(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)
	importEnglishCourse(t, h)
	const fixed = "I have a question."
	saveCorrection(t, h, "I has a question.", fixed, "我有一個問題。")

	answer := url.Values{"kind": {"sentence"}, "key": {fixed}, "picked": {"I has a question."}, "request_id": {"first-try"}}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data; got.Correct {
		t.Fatalf("answer = %+v, want the learner's own line scored wrong", got)
	}
	p, found, err := store.Get(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, fixed)
	if err != nil || !found || !p.DueAt.After(p.LastSeen) {
		t.Fatalf("progress = %+v (found %v, err %v), want the correction scheduled after its answer", p, found, err)
	}
	if got := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)); got.View == "sentence_quiz" && got.Data.Answer == fixed && p.DueAt.After(time.Now()) {
		t.Fatalf("the correction came back before its due time %v", p.DueAt)
	}

	// Move the card's last review and due time back together, as if the time
	// until it falls due had passed.
	passed := time.Until(p.DueAt) + time.Minute
	p.LastSeen, p.DueAt = p.LastSeen.Add(-passed), p.DueAt.Add(-passed)
	if err := store.Upsert(t.Context(), p); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	due := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.View != "sentence_quiz" || due.Data.Answer != fixed || !due.Data.FromDueQueue {
		t.Fatalf("due = %s %+v, want the correction from the review queue", due.View, due.Data)
	}
	review := url.Values{"kind": {"sentence"}, "key": {due.Data.ItemKey}, "picked": {fixed}, "due": {"1"}, "request_id": {"review"}}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", review)).Data; !got.Correct {
		t.Errorf("review answer = %+v, want it scored correct", got)
	}
	reviewed, _, err := store.Get(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, fixed)
	if err != nil || !reviewed.DueAt.After(time.Now()) || reviewed.Correct != p.Correct+1 {
		t.Errorf("after review = %+v (err %v), want it scheduled again with one more correct answer", reviewed, err)
	}
}

// The built-in reading and word list are Japanese, so an English app neither
// offers them on the home page nor puts the passages in the daily plan.
func TestEnglishAppOffersNoJapaneseReading(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)
	importEnglishCourse(t, h)
	home := getHome(t, h)
	if home.ReadingAvailable {
		t.Error("home offers reading in the English app")
	}
	if home.WordListAvailable {
		t.Error("home offers the word list in the English app")
	}
	if home.Day != nil && (home.Day.Article != "" || home.Day.ShadowSource != "") {
		t.Errorf("daily plan shadowing = %q from %q, want none", home.Day.Article, home.Day.ShadowSource)
	}
	if rec := serveStatus(h.handleReading, "/ui/reading?source=n5", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("Japanese passages: status %d, want 400", rec.Code)
	}

	japanese, _ := newTestHandlerWithStore(t)
	if home := getHome(t, japanese); !home.ReadingAvailable || !home.WordListAvailable {
		t.Errorf("the Japanese app offers reading %v and the word list %v, want both", home.ReadingAvailable, home.WordListAvailable)
	}
}

// The answer shapes the model fills name no language, so a second study
// language can use them as they are.
func TestAIAnswerFieldsNameNoLanguage(t *testing.T) {
	for name, schema := range map[string]any{"role-play": rolePlaySchema, "Live review": liveReviewSchema} {
		raw, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{`"japanese"`, `"ja"`, `"zh"`, `"to_japanese"`} {
			if strings.Contains(string(raw), field) {
				t.Errorf("%s schema names %s: %s", name, field, raw)
			}
		}
	}
}

// A lesson's path offers only the drills the server serves, so a server
// without the word drill gives a lesson's words no step.
func TestLessonPathOffersOnlyServedDrills(t *testing.T) {
	lesson := course.Lesson{Number: 1}
	for _, w := range []string{"学生\tがくせい", "先生\tせんせい", "本\tほん", "駅\tえき"} {
		word, reading, _ := strings.Cut(w, "\t")
		lesson.Entries = append(lesson.Entries, course.Entry{Word: word, Reading: reading, ItemKey: w})
	}
	for _, e := range []string{"学生です。", "先生です。", "本です。", "駅です。"} {
		lesson.Examples = append(lesson.Examples, course.Example{Target: e, Meaning: "意思"})
	}
	course := course.Course{Title: "練習帳", CurrentLesson: 1, Lessons: []course.Lesson{lesson}}
	day := &learningDay{answered: map[study.ItemKind]map[string]bool{}}
	for _, tt := range []struct {
		name   string
		drills []study.ItemKind
		words  bool
	}{
		{"every drill", nil, true},
		{"sentences only", []study.ItemKind{domain.ItemSentence}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerTeaching(t, nil, tt.drills...)
			var kinds []string
			for _, step := range h.lessonPath(course, 1, day, false) {
				kinds = append(kinds, step.Kind)
			}
			if !slices.Contains(kinds, "sentences") || slices.Contains(kinds, "words") != tt.words {
				t.Errorf("lesson steps = %v, want sentences and words %v", kinds, tt.words)
			}
		})
	}
}

// Every registered drill names itself in the labels the browser receives.
func TestDrillTitlesReachTheLabels(t *testing.T) {
	h := newTestHandlerWithDB(t)
	labels := h.labels()
	ui, ok := labels["ui"].(map[string]string)
	if !ok {
		t.Fatalf("ui labels have type %T", labels["ui"])
	}
	for kind, d := range h.drills {
		if ui[string(kind)] != d.Title || d.Title == "" {
			t.Errorf("label for %s = %q, want %q", kind, ui[string(kind)], d.Title)
		}
	}
}

// The lesson word drill asks an English course's own words: the meaning as
// the prompt and four words of the course to choose from. It records the
// answer under the word and shows its IPA, and the day's lesson path offers
// it in place of the Japanese vocabulary drill.
func TestEnglishLessonWords(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord, domain.ItemSentence)
	course := importEnglishCourse(t, h)

	asked := decodeEnvelope[lessonWordQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=lesson_word&course="+course+"&lesson=1", nil))
	if asked.View != "lesson_word_quiz" || len(asked.Data.Options) != 4 || !slices.Contains(asked.Data.Options, asked.Data.Answer) || asked.Data.Direction != domain.LessonWordRecall {
		t.Fatalf("question = %s %+v, want four English words to choose from", asked.View, asked.Data)
	}
	words := map[string]string{"student": "學生", "teacher": "老師", "station": "車站", "coffee": "咖啡"}
	if words[asked.Data.Answer] != asked.Data.Prompt {
		t.Fatalf("prompt %q asks for %q, want the word's meaning", asked.Data.Prompt, asked.Data.Answer)
	}
	answer := url.Values{"kind": {"lesson_word"}, "key": {asked.Data.ItemKey}, "picked": {asked.Data.Answer}}
	got := decodeEnvelope[lessonWordAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer))
	if got.View != "lesson_word_result" || !got.Data.Correct || got.Data.Reading == "" || got.Data.Speech != asked.Data.Answer {
		t.Fatalf("answer = %s %+v, want the word scored correct with its IPA", got.View, got.Data)
	}
	if _, found, err := store.Get(t.Context(), 0, domain.ItemLessonWord, domain.LessonWordRecall, asked.Data.Answer); err != nil || !found {
		t.Fatalf("progress for %q: found = %v (err %v), want the answer stored under the word", asked.Data.Answer, found, err)
	}

	seedDueProgress(t, store, domain.ItemLessonWord, domain.LessonWordRecall, "teacher")
	due := decodeEnvelope[lessonWordQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.View != "lesson_word_quiz" || due.Data.Answer != "teacher" || !due.Data.FromDueQueue {
		t.Fatalf("due = %s %+v, want the due word from the review queue", due.View, due.Data)
	}

	home := getHome(t, h)
	var steps []string
	for _, track := range home.Tracks {
		if track.Course != nil {
			for _, step := range track.Course.Today {
				steps = append(steps, step.Kind)
			}
		}
	}
	if !slices.Contains(steps, "lessonWords") || slices.Contains(steps, "words") {
		t.Errorf("lesson steps = %v, want the lesson word step in place of the vocabulary step", steps)
	}
	if !slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemLessonWord }) {
		t.Errorf("home cards = %+v, want the lesson word drill", home.Cards)
	}
}

// The Japanese app drills course words through the vocabulary drill and
// leaves the lesson word drill out.
func TestJapaneseAppLeavesOutLessonWords(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	if _, ok := h.drill(domain.ItemLessonWord); ok {
		t.Error("the Japanese app offers the lesson word drill")
	}
}
