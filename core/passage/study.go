package passage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const (
	maxStudyWordRunes    = 60
	maxStudyMeaningRunes = 60
)

// StudyWords lets a learner study the words they find in a text. A word of a textbook keeps its
// meaning there; any other is saved with the meaning the learner gives it. Both come before the
// other new words.
type StudyWords struct {
	Host webpart.Host
	Own  course.OwnWords
	// Reading is how a word outside the textbooks is read, or empty.
	Reading func(word string) string
}

// Words are those of the learner's textbooks and then their own, by their progress keys.
func (s StudyWords) Words(ctx context.Context, userID int64) (textbook, own []course.Word, err error) {
	courses, err := s.Host.Courses(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("load textbooks: %w", err)
	}
	taken := map[string]bool{}
	for _, c := range courses {
		for _, w := range c.Words(c.LastLesson(), false) {
			if !taken[w.ItemKey()] {
				taken[w.ItemKey()] = true
				textbook = append(textbook, w)
			}
		}
	}
	all, err := s.Own.Words(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("load own words: %w", err)
	}
	return textbook, slices.DeleteFunc(all, func(w course.Word) bool { return taken[w.ItemKey()] }), nil
}

// View is a word as the reading page shows it. Own says that the learner saved it.
func (s StudyWords) View(w course.Word, own bool, known progress.Words) Word {
	v := Word{Key: w.ItemKey(), Text: w.Text, Reading: w.Reading, Summary: w.Meaning, State: WordNew, Own: own}
	switch {
	case known.Met(v.Key):
		v.State = WordMet
	case known.Marks[v.Key] == study.MarkNext:
		v.State = WordNext
	}
	return v
}

func (s StudyWords) list(ctx context.Context, userID int64, reading bool) *StudyList {
	list := &StudyList{Words: []Word{}}
	if reading {
		return list
	}
	_, own, err := s.Words(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load the learner's own words", "error", err)
	}
	known, _ := s.Host.WordProgress(ctx, userID)
	for _, w := range slices.Backward(own) {
		list.Words = append(list.Words, s.View(w, true, known))
	}
	return list
}

// Requests are what the reading page asks for to study a word and to stop.
func (s StudyWords) Requests() []webpart.Request {
	return []webpart.Request{
		{Method: http.MethodPost, Path: "reading/study", Serve: signedIn(s.add)},
		{Method: http.MethodPost, Path: "reading/study/remove", Serve: signedIn(s.remove)},
	}
}

func signedIn(serve func(http.ResponseWriter, *http.Request, int64)) func(http.ResponseWriter, *http.Request, int64) {
	return func(w http.ResponseWriter, r *http.Request, userID int64) {
		if userID < 0 {
			webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "Guest mode cannot keep words. Please sign in first.", "訪客模式不能保存生字，請先登入。"))
			return
		}
		serve(w, r, userID)
	}
}

func (s StudyWords) add(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx, text, meaning := r.Context(), oneLine(r.PostFormValue("word")), oneLine(r.PostFormValue("meaning"))
	if text == "" || utf8.RuneCountInString(text) > maxStudyWordRunes {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad word")
		return
	}
	textbook, err := s.inTextbook(ctx, userID, text)
	if err == nil && !textbook {
		if problem := meaningProblem(r, meaning); problem != "" {
			webpart.RenderUserError(w, r, http.StatusUnprocessableEntity, problem)
			return
		}
		err = s.Own.Save(ctx, userID, course.Entry{Word: text, Reading: s.Reading(text), Meaning: meaning})
	}
	if errors.Is(err, course.ErrOwnWordsFull) {
		webpart.RenderUserError(w, r, http.StatusConflict, fmt.Sprintf(webpart.LocaleText(r, "You already keep %d words. Remove some first.", "你已經存了 %d 個生字，請先移除一些。"), course.MaxOwnWords))
		return
	}
	if err == nil {
		err = s.Host.Scheduler().Mark(ctx, userID, text, study.MarkNext)
	}
	s.answer(w, r, userID, text, err)
}

func meaningProblem(r *http.Request, meaning string) string {
	switch {
	case meaning == "":
		return webpart.LocaleText(r, "Write what the word means first.", "請先填這個字的意思。")
	case utf8.RuneCountInString(meaning) > maxStudyMeaningRunes:
		return fmt.Sprintf(webpart.LocaleText(r, "The meaning is too long. Use up to %d characters.", "意思太長了，最多 %d 個字。"), maxStudyMeaningRunes)
	}
	return ""
}

func (s StudyWords) remove(w http.ResponseWriter, r *http.Request, userID int64) {
	text := oneLine(r.PostFormValue("word"))
	s.answer(w, r, userID, text, cmp.Or(s.Own.Remove(r.Context(), userID, text), s.Host.Scheduler().Unmark(r.Context(), userID, text)))
}

func (s StudyWords) inTextbook(ctx context.Context, userID int64, key string) (bool, error) {
	textbook, _, err := s.Words(ctx, userID)
	return slices.ContainsFunc(textbook, func(w course.Word) bool { return w.ItemKey() == key }), err
}

func (s StudyWords) answer(w http.ResponseWriter, r *http.Request, userID int64, key string, err error) {
	var view Words
	if err == nil {
		view.Words, err = s.named(r.Context(), userID, key)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to change the words to study", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := s.Host.Render(w, r, "reading_words", view); err != nil {
		slog.WarnContext(r.Context(), "failed to render a word to study", "error", err)
	}
}

func (s StudyWords) named(ctx context.Context, userID int64, key string) ([]Word, error) {
	textbook, own, err := s.Words(ctx, userID)
	if err != nil {
		return nil, err
	}
	known, _ := s.Host.WordProgress(ctx, userID)
	for i, words := range [][]course.Word{textbook, own} {
		for _, w := range words {
			if w.ItemKey() == key {
				return []Word{s.View(w, i == 1, known)}, nil
			}
		}
	}
	return []Word{}, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
