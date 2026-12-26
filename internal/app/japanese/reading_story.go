package japanese

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

const (
	// storyMinWords is how many mastered words a story needs to say anything.
	storyMinWords = 30
	// maxStoryWords caps the words sent with a request. A new sample each time
	// also keeps one story from resembling the last.
	maxStoryWords = 300
	// storyMinSentences and storyMaxSentences bound what counts as a story.
	storyMinSentences = 3
	storyMaxSentences = 20
	// storyTimeout leaves the server time to answer before its write timeout,
	// also when the first draft needs a second.
	storyTimeout = 25 * time.Second
)

// storySchema makes the model answer in the shape parseStory reads.
var storySchema = map[string]any{
	"type":     "OBJECT",
	"required": []string{"title", "sentences"},
	"properties": map[string]any{
		"title": map[string]string{"type": "STRING"},
		"sentences": map[string]any{
			"type": "ARRAY",
			"items": map[string]any{
				"type":     "OBJECT",
				"required": []string{"text", "meaning"},
				"properties": map[string]any{
					"text":    map[string]string{"type": "STRING"},
					"meaning": map[string]string{"type": "STRING"},
				},
			},
		},
	},
}

// storyOffer says how many words the learner has mastered and how many a
// story needs.
type storyOffer struct {
	Words  int
	Needed int
}

func (rd readingPages) canWriteStories(r *http.Request, userID int64) bool {
	return rd.keepsOwnTexts(userID) && rd.Tutor(r).Story != "" && rd.AIAvailable(r.Context(), userID, domain.AIStory)
}

func (rd readingPages) storyOffer(r *http.Request, userID int64) *storyOffer {
	if !rd.canWriteStories(r, userID) {
		return nil
	}
	p, ok := rd.WordProgress(r.Context(), userID)
	if !ok {
		return nil
	}
	return &storyOffer{Words: len(masteredKeys(p)), Needed: storyMinWords}
}

// masteredKeys lists the words the learner mastered or marked known.
func masteredKeys(p progress.Words) []string {
	keys := make([]string, 0, len(p.Learned))
	for key := range p.Learned {
		keys = append(keys, key)
	}
	for key, mark := range p.Marks {
		if _, learned := p.Learned[key]; mark == domain.MarkKnown && !learned {
			keys = append(keys, key)
		}
	}
	return keys
}

// story has the AI write a short text from the words the learner knows and
// keeps it with their own texts.
func (rd readingPages) story(w http.ResponseWriter, r *http.Request, userID int64) {
	if !rd.canWriteStories(r, userID) {
		webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "AI texts require Gemini to be configured and an allowlisted account.", "AI 短文需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	p, ok := rd.WordProgress(r.Context(), userID)
	if !ok {
		webpart.RenderError(w, r, http.StatusServiceUnavailable, "word progress is unavailable")
		return
	}
	keys := masteredKeys(p)
	if len(keys) < storyMinWords {
		webpart.RenderUserError(w, r, http.StatusConflict, fmt.Sprintf(webpart.LocaleText(r,
			"Master %d words first, and the AI can write from them.", "先練熟 %d 個字，AI 才有字可以寫。"), storyMinWords))
		return
	}
	kept, err := rd.ownTexts.OwnTexts(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load own texts", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	// Before the request, or a full list would cost the learner one of the day's uses.
	if len(kept) >= domain.OwnTextLimit {
		renderOwnTextsFull(w, r)
		return
	}
	story, err := rd.writeStory(r, userID, p, storyWords(keys))
	if err != nil {
		rd.RenderAIError(w, r, domain.AIStory, err)
		return
	}
	rd.saveOwnText(w, r, userID, story)
}

// storyWords samples the words to build on, spelled as the prompt says.
func storyWords(keys []string) []string {
	rand.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	words := make([]string, 0, min(len(keys), maxStoryWords))
	for _, key := range keys[:min(len(keys), maxStoryWords)] {
		words = append(words, domain.WordKeyLabel(key))
	}
	return words
}

// writeStory asks for a draft and checks it against the learner's words, as
// the reading list measures any text. A draft that is too hard gets one second
// try that names the words to avoid; the easier of the two is kept.
func (rd readingPages) writeStory(r *http.Request, userID int64, p progress.Words, words []string) (domain.OwnText, error) {
	ctx, cancel := context.WithTimeout(r.Context(), storyTimeout)
	defer cancel()
	instruction := rd.Tutor(r).Story
	index := rd.learnerIndex(ctx, userID)
	draft := func(avoid []string) (domain.OwnText, articleWords, error) {
		prompt, err := json.Marshal(struct {
			Words []string
			Avoid []string `json:",omitempty"`
		}{words, avoid})
		if err != nil {
			return domain.OwnText{}, articleWords{}, fmt.Errorf("encode story words: %w", err)
		}
		var story domain.OwnText
		if err := rd.AskAI(ctx, userID, domain.AIStory, ai.Prompt{Instruction: instruction, Text: string(prompt), Schema: storySchema}, func(answer string) (err error) {
			story, err = parseStory(answer, time.Now())
			return err
		}); err != nil {
			return domain.OwnText{}, articleWords{}, err
		}
		known, err := rd.articleKnownWords(ownArticle(story), index, p)
		if err != nil {
			return domain.OwnText{}, articleWords{}, fmt.Errorf("measure a story: %w", err)
		}
		return story, known, nil
	}
	story, known, err := draft(nil)
	if err != nil || known.Readable {
		return story, err
	}
	second, better, err := draft(known.unknown)
	if err != nil {
		slog.WarnContext(ctx, "failed to rewrite a story that is too hard; keeping the first draft", "error", err)
		return story, nil
	}
	if better.Readable || better.Pct > known.Pct {
		return second, nil
	}
	return story, nil
}

func parseStory(answer string, now time.Time) (domain.OwnText, error) {
	var raw struct {
		Title     string `json:"title"`
		Sentences []struct {
			Text    string `json:"text"`
			Meaning string `json:"meaning"`
		} `json:"sentences"`
	}
	if err := json.Unmarshal([]byte(answer), &raw); err != nil {
		return domain.OwnText{}, fmt.Errorf("decode story: %w", err)
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	story := domain.OwnText{Title: oneLine(raw.Title), ByAI: true, Created: now}
	for _, s := range raw.Sentences {
		text, meaning := oneLine(s.Text), oneLine(s.Meaning)
		if text == "" {
			continue
		}
		if meaning == "" {
			return domain.OwnText{}, errors.New("a story sentence has no translation")
		}
		if utf8.RuneCountInString(text) > domain.OwnTextLineMaxRunes {
			return domain.OwnText{}, errors.New("a story sentence is too long")
		}
		story.Sentences = append(story.Sentences, text)
		story.Meanings = append(story.Meanings, meaning)
	}
	if n := len(story.Sentences); n < storyMinSentences || n > storyMaxSentences {
		return domain.OwnText{}, fmt.Errorf("story has %d sentences", n)
	}
	if !domain.HasKana(strings.Join(story.Sentences, "")) {
		return domain.OwnText{}, errors.New("story is not in Japanese")
	}
	if story.Title == "" || utf8.RuneCountInString(story.Title) > domain.OwnTextTitleMaxRunes {
		story.Title = titleFromText(story.Sentences[0])
	}
	return story, nil
}
