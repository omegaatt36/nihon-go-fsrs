package webapp

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestShadowingFollowsTheTextbook(t *testing.T) {
	payload := `{"book":"Primer","lessons":[{"lesson":1,"title":"Hello","words":[
		{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}],"examples":[
		{"ja":"私は学生です。","zh":"我是學生。"},
		{"ja":"これは本です。","zh":"這是書。"}]}]}`
	h, store := newTestHandlerWithAudio(t, map[string]domain.AudioManifestItem{
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。", Reading: "わたしはがくせいです。",
			File: "examples/watashi.mp3", Rev: "e111",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
	})
	prefs := &fakeLearnerPreferencesStore{rows: map[int64]learner.Preferences{}}
	h.preferences = prefs
	serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {payload}})

	day := getHome(t, h).Day
	if day == nil || day.ShadowHref != "/ui/reading?source=course&shadow=daily" || len(day.Sentences) != 1 {
		t.Fatalf("day = %+v, want one textbook sentence to shadow", day)
	}

	view := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/reading?source=course&shadow=daily", nil)).Data
	a := view.Article
	if a == nil || a.ID != day.Article || len(a.Sentences) != 1 || a.Translations[0] != "我是學生。" {
		t.Fatalf("article = %+v, want lesson 1's sentence that has a clip", a)
	}
	if a.Authors == nil {
		t.Error("daily shadowing article returned null authors, want an empty array")
	}
	if len(view.SentenceAudio) != 1 || view.SentenceAudio[0] == "" {
		t.Errorf("sentence audio = %v, want the example clip", view.SentenceAudio)
	}
	if !slices.ContainsFunc(a.Sentences[0], func(s domain.RubySegment) bool { return s.Reading != "" }) {
		t.Errorf("sentence = %+v, want furigana", a.Sentences[0])
	}
	if view.AIAllowed || !slices.ContainsFunc(view.Sources, func(s reading.Source) bool { return s.ID == "course" }) {
		t.Errorf("AIAllowed = %v, sources = %+v; want no tutor and the textbook listed", view.AIAllowed, view.Sources)
	}

	form := url.Values{"article": {a.ID}, "revision": {a.Revision}, "rating": {"good"}, "attempt": {"attempt-good"}, "sentence": {"0"}}
	serve(t, pageHandler(t, h, "POST reading/shadow"), "/ui/api/reading/shadow", form)
	if _, found, err := store.Get(t.Context(), 0, domain.ItemShadow, "repeat", shadowKey(*a, 0)); err != nil || !found {
		t.Fatalf("textbook shadow card found = %v, err = %v", found, err)
	}
	if day := getHome(t, h).Day; day.Shadowed != 1 {
		t.Errorf("shadowed = %d, want 1", day.Shadowed)
	}

	prefs.rows[0] = learner.Preferences{Settings: []byte(`{}`), Prefs: []byte(`{"focus":"n5"}`)}
	if day := getHome(t, h).Day; day.ShadowHref != "/ui/reading?source=n5&shadow=daily" {
		t.Errorf("shadowing opens %q with an N5 focus, want the N5 passages", day.ShadowHref)
	}
}

func TestFinishedShadowingOpensTheListWithDueSentences(t *testing.T) {
	payload := `{"book":"Primer","lessons":[{"lesson":1,"title":"Hello","words":[
		{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}],"examples":[
		{"ja":"私は学生です。","zh":"我是學生。"}]}]}`
	h, _ := newTestHandlerWithAudio(t, map[string]domain.AudioManifestItem{
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。", Reading: "わたしはがくせいです。",
			File: "examples/watashi.mp3", Rev: "e111",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
	})
	h.preferences = &fakeLearnerPreferencesStore{rows: map[int64]learner.Preferences{}}
	serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {payload}})
	ctx := t.Context()
	n5, err := reading.New().Load(ctx, "n5")
	if err != nil {
		t.Fatal(err)
	}
	course := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=course", nil)).Data.Feed
	if len(course.Articles) == 0 {
		t.Fatal("textbook has no sentence to shadow")
	}
	shadow := func(key, picked string, at time.Time) {
		t.Helper()
		if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemShadow, "repeat", key, false, study.InputSpoken, at, study.AnswerAttempt{Picked: picked}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		shadow(shadowKey(n5.Articles[1], i), "good", time.Now())
	}

	steps := []struct {
		name string
		due  string
		want string
	}{
		{name: "nothing due opens the textbook", want: "course"},
		{name: "an N5 sentence due opens the N5 passages", due: shadowKey(n5.Articles[0], 0), want: "n5"},
		{name: "a textbook sentence due opens the textbook first", due: shadowKey(course.Articles[0], 0), want: "course"},
	}
	for _, step := range steps {
		if step.due != "" {
			shadow(step.due, "again", time.Now().Add(-24*time.Hour))
		}
		day := getHome(t, h).Day
		if day == nil || day.Shadowed != 3 || day.ShadowHref != "/ui/reading?source="+step.want {
			t.Fatalf("%s: day = %+v, want three shadowed and source %q", step.name, day, step.want)
		}
	}
}
