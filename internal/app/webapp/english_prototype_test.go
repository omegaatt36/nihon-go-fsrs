package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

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
	LiveReview: "You check a recorded English speaking practice. Write zh and note in Traditional Chinese as used in Taiwan.",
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
