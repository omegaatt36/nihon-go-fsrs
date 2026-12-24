package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

const storyPath = "/ui/api/reading/own/story"

func storyAnswer(t *testing.T, title string, sentences ...string) string {
	t.Helper()
	type line struct {
		Text    string `json:"text"`
		Meaning string `json:"meaning"`
	}
	lines := make([]line, len(sentences))
	for i, s := range sentences {
		lines[i] = line{s, "翻譯"}
	}
	answer, err := json.Marshal(map[string]any{"title": title, "sentences": lines})
	if err != nil {
		t.Fatal(err)
	}
	return string(answer)
}

// testCatalogWords returns n words of the test word list, 水 first.
func testCatalogWords(t *testing.T, n int) []domain.Word {
	t.Helper()
	all := testutil.Catalog().Words
	i := slices.IndexFunc(all, func(w domain.Word) bool { return w.Kanji == "水" })
	if i < 0 || len(all) < n {
		t.Fatalf("the test word list has %d words, 水 at %d", len(all), i)
	}
	all = slices.Clone(all)
	all[0], all[i] = all[i], all[0]
	return all[:n]
}

// storyFixture is a server whose model gives answers in turn and keeps the
// words each request asked it to avoid. An empty answer is an outage.
type storyFixture struct {
	h     *Handler
	usage *fakeAIUsage
	avoid [][]string
}

func newStoryFixture(t *testing.T, known []domain.Word, answers ...string) *storyFixture {
	t.Helper()
	h, _ := newTestHandlerWithStore(t)
	for _, w := range known {
		if err := h.scheduler.Mark(t.Context(), 0, w.ItemKey(), domain.MarkKnown); err != nil {
			t.Fatal(err)
		}
	}
	f := &storyFixture{h: h, usage: newFakeAIUsage()}
	gemini := &fakeGemini{transport: liveTransportFunc(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Contents []struct{ Parts []struct{ Text string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("model request: %v", err)
		}
		var prompt struct{ Words, Avoid []string }
		if err := json.Unmarshal([]byte(body.Contents[0].Parts[0].Text), &prompt); err != nil {
			t.Errorf("story prompt: %v", err)
		}
		if len(prompt.Words) != len(known) {
			t.Errorf("sent %d words, want the %d the learner knows", len(prompt.Words), len(known))
		}
		f.avoid = append(f.avoid, prompt.Avoid)
		w := httptest.NewRecorder()
		answer := ""
		if len(f.avoid) <= len(answers) {
			answer = answers[len(f.avoid)-1]
		}
		if answer == "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return w.Result(), nil
		}
		_, _ = w.WriteString(geminiTextReply(t, answer))
		return w.Result(), nil
	})}
	h.ai = testAI(t, gemini, f.usage, nil)
	return f
}

func TestTheAIWritesFromWordsTheLearnerKnows(t *testing.T) {
	known := testCatalogWords(t, storyMinWords)
	easy := storyAnswer(t, "水", strings.Repeat(known[0].Kanji+"です。", 4), known[0].Kanji+"です。", strings.Repeat(known[0].Kanji+"です。", 6))
	hard := storyAnswer(t, "政治", "経済です。", "政治です。", "憲法です。")
	for _, tc := range []struct {
		name     string
		answers  []string
		requests int
		title    string
	}{
		{"an easy draft is kept", []string{easy}, 1, "水"},
		{"a hard draft is written again", []string{hard, easy}, 2, "水"},
		{"a second draft that is no easier is dropped", []string{hard, strings.Replace(hard, "政治", "国会", 1)}, 2, "政治"},
		{"a failed second try keeps the first draft", []string{hard, ""}, 2, "政治"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStoryFixture(t, known, tc.answers...)
			saved := decodeEnvelope[ownTextSavedView](t, serve(t, f.h.handleStory, storyPath, url.Values{})).Data
			got := decodeEnvelope[readingView](t, serve(t, f.h.handleReading, "/ui/api/reading?source=own&id="+saved.ID, nil)).Data
			if got.Article == nil || got.Article.Title != tc.title || !got.Article.ByAI || len(got.Article.Translations) != len(got.Article.Sentences) {
				t.Errorf("article = %+v, want %q by the AI with a translation for each sentence", got.Article, tc.title)
			}
			if len(f.avoid) != tc.requests {
				t.Fatalf("asked the model %d times, want %d", len(f.avoid), tc.requests)
			}
			if tc.requests == 2 && strings.Join(f.avoid[1], " ") != "経済 政治 憲法" {
				t.Errorf("second try avoids %q, want the words the learner does not know", f.avoid[1])
			}
		})
	}
}

func TestStoriesNeedWordsAndRoom(t *testing.T) {
	t.Run("too few words", func(t *testing.T) {
		f := newStoryFixture(t, testCatalogWords(t, 1))
		view := decodeEnvelope[readingView](t, serve(t, f.h.handleReading, "/ui/api/reading?source=own", nil)).Data
		if view.Story == nil || view.Story.Words != 1 || view.Story.Needed != storyMinWords {
			t.Errorf("offer = %+v, want 1 of %d words", view.Story, storyMinWords)
		}
		if rec := serveStatus(f.h.handleStory, storyPath, url.Values{}); rec.Code != http.StatusConflict || len(f.avoid) != 0 {
			t.Errorf("status %d after %d requests, want 409 before asking the model", rec.Code, len(f.avoid))
		}
	})
	t.Run("no room", func(t *testing.T) {
		f := newStoryFixture(t, testCatalogWords(t, storyMinWords))
		for range domain.OwnTextLimit {
			saveOwn(t, f.h, "", "朝です。")
		}
		if rec := serveStatus(f.h.handleStory, storyPath, url.Values{}); rec.Code != http.StatusConflict || len(f.avoid) != 0 {
			t.Errorf("status %d after %d requests, want 409 before asking the model", rec.Code, len(f.avoid))
		}
	})
	t.Run("the model is down", func(t *testing.T) {
		f := newStoryFixture(t, testCatalogWords(t, storyMinWords))
		if rec := serveStatus(f.h.handleStory, storyPath, url.Values{}); rec.Code != http.StatusBadGateway || f.usage.total(domain.AIStory) != 0 {
			t.Errorf("status %d with %d uses counted, want 502 and none", rec.Code, f.usage.total(domain.AIStory))
		}
	})
	t.Run("no AI", func(t *testing.T) {
		h, _ := newTestHandlerWithStore(t)
		if view := decodeEnvelope[readingView](t, serve(t, h.handleReading, "/ui/api/reading?source=own", nil)).Data; view.Story != nil {
			t.Errorf("offer without AI = %+v", view.Story)
		}
		if rec := serveStatus(h.handleStory, storyPath, url.Values{}); rec.Code != http.StatusForbidden {
			t.Errorf("status %d without AI, want 403", rec.Code)
		}
	})
}

func TestParseStoryRefusesWhatIsNoStory(t *testing.T) {
	long := strings.Repeat("あ", domain.OwnTextLineMaxRunes+1)
	for name, answer := range map[string]string{
		"not JSON":       "昔々",
		"too short":      storyAnswer(t, "朝", "朝です。", " ", "夜です。"),
		"not Japanese":   storyAnswer(t, "早上", "早上好。", "你好。", "再見。"),
		"endless line":   storyAnswer(t, "朝", "朝です。", long, "夜です。"),
		"no translation": `{"title":"朝","sentences":[{"text":"朝です。","meaning":"早上。"},{"text":"昼です。","meaning":""},{"text":"夜です。","meaning":"晚上。"}]}`,
	} {
		if got, err := parseStory(answer, time.Now()); err == nil {
			t.Errorf("%s: parsed as %+v", name, got)
		}
	}
	got, err := parseStory(storyAnswer(t, " ", "朝\nです。", "昼です。", "夜です。"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Title == "" || strings.Contains(strings.Join(got.Sentences, ""), "\n") {
		t.Errorf("story = %+v, want a title and one line for each sentence", got)
	}
}
