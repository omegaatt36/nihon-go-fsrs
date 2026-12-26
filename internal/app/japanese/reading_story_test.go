package japanese

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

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
