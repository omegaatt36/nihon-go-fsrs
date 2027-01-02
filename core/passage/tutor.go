package passage

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

// Tutor answers questions about a sentence with the AI.
type Tutor struct {
	Host webpart.Host
	// Feed finds a source's articles; an error with articles means that they are older ones.
	Feed func(ctx context.Context, userID int64, source string) (Feed, error)
}

// Ask answers a question about one sentence of an article. The model is sent that sentence and two on
// each side, never the whole text.
func (t Tutor) Ask(w http.ResponseWriter, r *http.Request, userID int64) {
	if !t.Host.AIAvailable(r.Context(), userID, ai.Reading) {
		webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "AI reading tutor requires Gemini to be configured and an allowlisted account.", "AI 陪讀需要設定 Gemini，並以允許的帳號登入。"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "Question is too long or formatted incorrectly.", "問題內容過長或格式錯誤。"))
		return
	}
	question := strings.TrimSpace(r.PostForm.Get("question"))
	index, err := strconv.Atoi(r.PostForm.Get("sentence"))
	if err != nil || index < 0 || question == "" || utf8.RuneCountInString(question) > 500 {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "Select a sentence and enter a question of up to 500 characters.", "請選一句文章並輸入 500 字以內的問題。"))
		return
	}
	source := r.PostForm.Get("source")
	feed, err := t.Feed(r.Context(), userID, source)
	if err != nil && len(feed.Articles) == 0 {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
		webpart.RenderUserError(w, r, http.StatusBadGateway, webpart.LocaleText(r, "Could not load articles right now. Please try again later.", "目前無法取得文章，請稍後重試。"))
		return
	}
	id := r.PostForm.Get("id")
	revision := r.PostForm.Get("revision")
	var contextLines []string
	title, selected := "", ""
	for _, article := range feed.Articles {
		if article.ID != id {
			continue
		}
		if revision == "" || revision != article.Revision {
			webpart.RenderUserError(w, r, http.StatusConflict, webpart.LocaleText(r, "Please reload this article before asking about a sentence.", "請重新載入這篇文章，再選句提問。"))
			return
		}
		if index >= len(article.Sentences) {
			break
		}
		title = article.Title
		for i := max(0, index-2); i < min(len(article.Sentences), index+3); i++ {
			line := plain(article.Sentences[i])
			if i == index {
				selected = line
			}
			contextLines = append(contextLines, line)
		}
		break
	}
	if selected == "" {
		webpart.RenderUserError(w, r, http.StatusNotFound, webpart.LocaleText(r, "Could not find that article or sentence. Please select again.", "找不到指定的文章或句子，請重新選擇。"))
		return
	}
	data := struct {
		Title    string
		Context  []string
		Selected string
		Question string
	}{title, contextLines, selected, question}
	prompt, _ := json.Marshal(data)
	if len(prompt) > 24000 {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "This passage section is too long; please pick a shorter sentence.", "這段內容過長，請選擇較短的句子。"))
		return
	}
	var answer string
	if err := t.Host.AskAI(r.Context(), userID, ai.Reading, ai.Prompt{Instruction: t.Host.Tutor(r).ReadingTutor, Text: string(prompt)}, func(text string) error {
		answer = text
		return nil
	}); err != nil {
		t.Host.RenderAIError(w, r, ai.Reading, err)
		return
	}
	if err := t.Host.Render(w, r, "reading_answer", struct {
		Answer string
	}{answer}); err != nil {
		slog.WarnContext(r.Context(), "failed to render reading answer", "error", err)
	}
}
