package webapp

import (
	"net/url"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestShadowingFollowsTheTextbook(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	prefs := &fakeLearnerPreferencesStore{rows: map[int64]domain.LearnerPreferences{}}
	h.preferences = prefs
	payload := `{"book":"Primer","lessons":[{"lesson":1,"title":"Hello","words":[
		{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}],"examples":[
		{"ja":"私は学生です。","zh":"我是學生。"},
		{"ja":"これは本です。","zh":"這是書。"}]}]}`
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。", Reading: "わたしはがくせいです。",
			File: "examples/watashi.mp3", Rev: "e111",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
	})
	serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {payload}})

	day := getHome(t, h).Day
	if day == nil || day.ShadowSource != courseShadowSource || len(day.Sentences) != 1 {
		t.Fatalf("day = %+v, want one textbook sentence to shadow", day)
	}

	view := decodeEnvelope[readingView](t, serve(t, h.handleReading, "/ui/reading?source=course&shadow=daily", nil)).Data
	a := view.Article
	if a == nil || a.ID != day.Article || len(a.Sentences) != 1 || a.Translations[0] != "我是學生。" {
		t.Fatalf("article = %+v, want lesson 1's sentence that has a clip", a)
	}
	if len(view.SentenceAudio) != 1 || view.SentenceAudio[0] == "" {
		t.Errorf("sentence audio = %v, want the example clip", view.SentenceAudio)
	}
	if !slices.ContainsFunc(a.Sentences[0], func(s domain.RubySegment) bool { return s.Reading != "" }) {
		t.Errorf("sentence = %+v, want furigana", a.Sentences[0])
	}
	if view.AIAllowed || !slices.ContainsFunc(view.Sources, func(s reading.Source) bool { return s.ID == courseShadowSource }) {
		t.Errorf("AIAllowed = %v, sources = %+v; want no tutor and the textbook listed", view.AIAllowed, view.Sources)
	}

	form := url.Values{"article": {a.ID}, "revision": {a.Revision}, "rating": {"good"}, "attempt": {"attempt-good"}, "sentence": {"0"}}
	serve(t, h.handleShadow, "/ui/api/reading/shadow", form)
	if _, found, err := store.Get(t.Context(), 0, domain.ItemShadow, "repeat", shadowKey(*a, 0)); err != nil || !found {
		t.Fatalf("textbook shadow card found = %v, err = %v", found, err)
	}
	if day := getHome(t, h).Day; day.Shadowed != 1 {
		t.Errorf("shadowed = %d, want 1", day.Shadowed)
	}

	prefs.rows[0] = domain.LearnerPreferences{Settings: []byte(`{}`), Prefs: []byte(`{"focus":"n5"}`)}
	if day := getHome(t, h).Day; day.ShadowSource != "n5" {
		t.Errorf("shadow source = %q with an N5 focus, want n5", day.ShadowSource)
	}
}
