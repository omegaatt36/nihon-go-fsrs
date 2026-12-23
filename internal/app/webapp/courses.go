package webapp

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// coursesView lists the learner's imported textbooks and holds the import form.
type coursesView struct {
	Courses []courseSummaryView
	// Error explains why an import was refused; Data echoes the pasted text so
	// the learner can fix it in place.
	Error string
	Data  string
	// Guest is true for guest accounts, which cannot import.
	Guest  bool
	status int
}

type courseEntryView struct {
	Word    string
	Reading string
	Meaning string
	POS     string
	Key     string
	// Own is true for a word drilled from the textbook's own reading and
	// meaning because the word list has no match for it.
	Own            bool
	Learned        bool
	Audio          string
	PitchDemoAudio string
	PitchDemoText  string
}

// courseExampleView is one example sentence; Understood is true once the
// sentence drill counts it learned.
type courseExampleView struct {
	JA         string
	ZH         string
	Understood bool
	Audio      string
}

// courseLineView is one line of a lesson's dialogue.
type courseLineView struct {
	Speaker string
	JA      string
	ZH      string
	Audio   string
}

type courseLessonView struct {
	Number int
	Title  string
	Words  int
	// Matched counts the lesson's drillable words: those on the word list and
	// those drilled as the textbook's own words.
	Matched  int
	Learned  int
	Entries  []courseEntryView
	Examples []courseExampleView
	// Dialogue is the lesson's conversation in the book's order.
	Dialogue []courseLineView
	// CanDo measures how much of the lesson the learner already has in hand.
	CanDo course.LessonCanDo
	// Grammar explains the lesson's grammar points, for textbooks the app has notes for.
	Grammar []grammarNoteView
	// Orders counts the lesson's sentences the word-order drill can cut into chunks.
	Orders int
	// Check is the lesson's end-of-lesson check; nil when checks are off.
	Check *lessonCheckView `json:",omitempty"`
}

// courseImportView reports what an import matched, so the learner can see
// which words drill from the textbook's own reading and meaning instead of the
// word list. Lessons lists the lesson numbers the file held; Partial is true
// when only those lessons were replaced.
type courseImportView struct {
	Lessons []int
	Partial bool
	Entries int
	Matched int
	// Own counts the words drilled as the textbook's own words; Unmatched
	// lists the first of them.
	Own       int
	Unmatched []string
	// Skipped counts the words that cannot be drilled: no kana reading.
	Skipped int
}

type courseView struct {
	ID            int64
	Title         string
	CurrentLesson int
	// OpenLesson is the lesson the link named, such as a cell of the textbook
	// map; 0 opens the page on the current lesson.
	OpenLesson int
	Lessons    []courseLessonView
	Imported   *courseImportView
	// RolePlay is true when the learner can replay the current lesson's
	// dialogue with the AI partner.
	RolePlay bool
}

func (h *Handler) handleCourses(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.coursesEnabled(w, r) {
		return
	}
	h.renderCourses(w, r, userID, coursesView{})
}

func (h *Handler) renderCourses(w http.ResponseWriter, r *http.Request, userID int64, v coursesView) {
	courses, err := h.courses.Courses(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list courses", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	// The store counts words on the word list; own words drill too.
	full, err := h.loadCourses(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to count own course words", "error", err)
	}
	drillable := map[int64]int{}
	for _, c := range full {
		for _, l := range c.Lessons {
			for _, e := range l.Entries {
				if domain.CourseEntryKey(e) != "" {
					drillable[c.ID]++
				}
			}
		}
	}
	maps := h.courseMaps(r.Context(), userID, full)
	v.Courses = make([]courseSummaryView, 0, len(courses))
	for _, c := range courses {
		if n, ok := drillable[c.ID]; ok {
			c.Matched = n
		}
		sv := courseSummaryView{Summary: c, Map: maps[c.ID]}
		for _, cell := range sv.Map {
			if cell.State == lessonDone {
				sv.Done++
			}
		}
		v.Courses = append(v.Courses, sv)
	}
	v.Guest = userID < 0
	if err := h.render(w, r, "courses", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render courses", "error", err)
	}
}

func (h *Handler) coursesEnabled(w http.ResponseWriter, r *http.Request) bool {
	if h.courses == nil {
		renderError(w, r, http.StatusNotImplemented, "courses not configured")
		return false
	}
	return true
}

func courseSizeError(r *http.Request) string {
	return fmt.Sprintf(localeText(r, "Use a file of %d MiB or less.", "請使用不超過 %d MiB 的檔案。"), course.MaxBytes>>20)
}

func courseImportError(r *http.Request, data string, err error) string {
	if len(data) > course.MaxBytes {
		return courseSizeError(r)
	}
	if field, ok := errors.AsType[*course.FieldError](err); ok {
		switch field.Field {
		case "type":
			return fmt.Sprintf(localeText(r, "Use word, example or dialogue for type in row %d.", "請將第 %d 列的 type 設為 word、example 或 dialogue。"), field.Row)
		case "book":
			return fmt.Sprintf(localeText(r, "Use the same book title in row %d as in the first row.", "第 %d 列的 book 必須和第一筆資料相同。"), field.Row)
		case "lesson":
			if field.Row > 0 {
				return fmt.Sprintf(localeText(r, "Enter a lesson number in row %d.", "請在第 %d 列填入數字課號。"), field.Row)
			}
			return fmt.Sprintf(localeText(r, "Check lesson %d. Each lesson needs a unique number from 1 to 9999.", "請檢查課號 %d。課號必須是 1 到 9999 之間的整數，且不可重複。"), field.Lesson)
		case "words":
			return fmt.Sprintf(localeText(r, "In lesson %d, enter ja or kana for word %d.", "請填寫第 %d 課第 %d 個單字的 ja 或 kana。"), field.Lesson, field.Item)
		case "examples":
			return fmt.Sprintf(localeText(r, "In lesson %d, enter ja for example %d.", "請填寫第 %d 課第 %d 個例句的 ja。"), field.Lesson, field.Item)
		case "dialogue":
			return fmt.Sprintf(localeText(r, "In lesson %d, enter ja for dialogue line %d.", "請填寫第 %d 課會話第 %d 句的 ja。"), field.Lesson, field.Item)
		}
	}
	if mismatch, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && mismatch.Field != "" {
		return fmt.Sprintf(localeText(r, "Check the value type for %s against the JSON example.", "請對照 JSON 範例，檢查 %s 欄位的資料型別。"), mismatch.Field)
	}
	text := strings.TrimSpace(strings.TrimPrefix(data, "\ufeff"))
	idx := max(strings.Index(data, text), 0)
	start := strings.Count(data[:idx], "\n") + 1
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		offset := min(max(int(syntax.Offset)-1, 0), len(text))
		line := start + strings.Count(text[:offset], "\n")
		return fmt.Sprintf(localeText(r, "Check the JSON syntax on line %d. Use double quotes around field names and text.", "請檢查第 %d 行的 JSON 格式，欄位名稱和文字都要加雙引號。"), line)
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return localeText(r, "The JSON is incomplete. Check the closing quotes and brackets.", "JSON 不完整，請檢查結尾的引號和括號。")
	}
	if row, ok := errors.AsType[*csv.ParseError](err); ok {
		return fmt.Sprintf(localeText(r, "Check the quotation marks on line %d of the table.", "請檢查表格第 %d 行的引號。"), start+row.Line-1)
	}
	return localeText(r, "Check the book title (book), lesson numbers (lesson) and field names against the examples below.", "請對照下方範例，檢查書名（book）、課號（lesson）和欄位名稱。")
}

// handleCourseImport stores a pasted course file for the learner. Guests are
// refused because their data is purged and nothing would clean the course up.
func (h *Handler) handleCourseImport(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.coursesEnabled(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 3*course.MaxBytes)
	if err := r.ParseForm(); err != nil {
		renderUserError(w, r, http.StatusRequestEntityTooLarge, courseSizeError(r))
		return
	}
	data := r.PostFormValue("data")
	if userID < 0 {
		h.renderCourses(w, r, userID, coursesView{Error: localeText(r, "Guest mode cannot import textbooks. Please sign in first.", "訪客模式不能匯入課本，請先登入。"), status: http.StatusForbidden})
		return
	}
	parsed, err := course.Parse(strings.NewReader(data), h.language.CourseRules)
	if err != nil {
		msg := courseImportError(r, data, err)
		h.renderCourses(w, r, userID, coursesView{Error: msg, Data: data, status: http.StatusUnprocessableEntity})
		return
	}
	built := h.catalog.BuildCourse(parsed)
	id, err := h.courses.SaveCourse(r.Context(), userID, built, !parsed.Partial)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to save course", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	imported := courseImportView{Partial: parsed.Partial}
	for _, l := range built.Lessons {
		imported.Lessons = append(imported.Lessons, l.Number)
		for _, e := range l.Entries {
			imported.Entries++
			switch _, own := domain.OwnWord(e); {
			case e.ItemKey != "":
				imported.Matched++
			case own:
				imported.Own++
				if len(imported.Unmatched) < 30 {
					imported.Unmatched = append(imported.Unmatched, entryLabel(e))
				}
			default:
				imported.Skipped++
			}
		}
	}
	h.renderCourse(w, r, userID, id, &imported)
}

func entryLabel(e course.Entry) string {
	if e.Word != "" && e.Reading != "" && e.Word != e.Reading {
		return e.Word + "（" + e.Reading + "）"
	}
	if e.Word != "" {
		return e.Word
	}
	return e.Reading
}

func (h *Handler) handleCourse(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.coursesEnabled(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	h.renderCourse(w, r, userID, id, nil)
}

func (h *Handler) renderCourse(w http.ResponseWriter, r *http.Request, userID, id int64, imported *courseImportView) {
	c, found, err := h.courses.Course(r.Context(), userID, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	learned, err := h.scheduler.LearnedKeys(r.Context(), userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load learned words for a course", "error", err)
	}
	marks := h.scheduler.MarksFor(r.Context(), userID)
	knowsWord := progress.Words{Learned: learned, Marks: marks}.IsLearned
	knowsSentence := h.learnedSentences(r.Context(), userID)
	v := courseView{ID: c.ID, Title: c.Title, CurrentLesson: c.CurrentLesson, OpenLesson: linkedLesson(r, c), Imported: imported, RolePlay: h.aiAvailable(r.Context(), userID, domain.AIRolePlay)}
	var askable func(string) bool
	checks := h.lessonChecksFor(r.Context(), userID, c.ID)
	if h.lessonChecks != nil {
		askable = h.checkableWords(r.Context(), userID)
	}
	for _, l := range c.Lessons {
		lv := courseLessonView{Number: l.Number, Title: l.Title, Words: len(l.Entries), Grammar: h.grammarNotes(c, l.Number), Orders: len(h.catalog.CourseOrders(c, l.Number, true)), CanDo: c.CanDo(l.Number, domain.CourseEntryKey, knowsWord, knowsSentence)}
		if askable != nil {
			lv.Check = h.lessonCheckFor(c, l.Number, askable, checks)
		}
		for _, ex := range l.Examples {
			ja := strings.TrimSpace(ex.Target)
			lv.Examples = append(lv.Examples, courseExampleView{
				JA:         ex.Target,
				ZH:         ex.Meaning,
				Understood: strings.TrimSpace(ex.Meaning) != "" && knowsSentence(ja),
				Audio:      h.catalog.ExampleAudio(ex.Target),
			})
		}
		for _, d := range l.Dialogue {
			lv.Dialogue = append(lv.Dialogue, courseLineView{Speaker: d.Speaker, JA: d.Target, ZH: d.Meaning, Audio: h.catalog.ExampleAudio(d.Target)})
		}
		for _, e := range l.Entries {
			key := domain.CourseEntryKey(e)
			audio, demoAudio, demoText := h.catalog.CourseEntryAudio(e)
			ev := courseEntryView{
				Word:           e.Word,
				Reading:        e.Reading,
				Meaning:        e.Meaning,
				POS:            e.POS,
				Key:            key,
				Own:            e.ItemKey == "" && key != "",
				Audio:          audio,
				PitchDemoAudio: demoAudio,
				PitchDemoText:  demoText,
			}
			if key != "" {
				lv.Matched++
				if knowsWord(key) {
					ev.Learned = true
					lv.Learned++
				}
			}
			lv.Entries = append(lv.Entries, ev)
		}
		v.Lessons = append(v.Lessons, lv)
	}
	if err := h.render(w, r, "course", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render course", "error", err)
	}
}

// linkedLesson is the lesson of c that the page's address names, 0 when it
// names none or one the book does not have.
func linkedLesson(r *http.Request, c course.Course) int {
	number, err := strconv.Atoi(r.URL.Query().Get("lesson"))
	if err != nil || !slices.ContainsFunc(c.Lessons, func(l course.Lesson) bool { return l.Number == number }) {
		return 0
	}
	return number
}

func (h *Handler) handleCourseCurrent(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.coursesEnabled(w, r) {
		return
	}
	id, idErr := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	lesson, lessonErr := strconv.Atoi(r.PostFormValue("lesson"))
	if idErr != nil || lessonErr != nil || lesson < 1 {
		renderError(w, r, http.StatusBadRequest, "invalid lesson")
		return
	}
	found, err := h.courses.SetCurrentLesson(r.Context(), userID, id, lesson)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to set current lesson", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	// Moving on from the home screen stays there.
	if r.PostFormValue("then") == "home" {
		h.handleHome(w, r)
		return
	}
	h.renderCourse(w, r, userID, id, nil)
}

func (h *Handler) handleCourseDelete(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.coursesEnabled(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	if err != nil {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	found, err := h.courses.DeleteCourse(r.Context(), userID, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to delete course", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	h.renderCourses(w, r, userID, coursesView{})
}

// courseScope narrows the vocabulary drill to a course's lessons: every lesson
// up to Lesson, or that lesson alone when Only is set.
type courseScope struct {
	Course int64
	Lesson int
	Only   bool
}

// parseCourseScope reads course, lesson and scope from a quiz URL or a summary
// form. ok is false when no course is named.
func parseCourseScope(v url.Values) (courseScope, bool) {
	id, err := strconv.ParseInt(v.Get("course"), 10, 64)
	if err != nil || id <= 0 {
		return courseScope{}, false
	}
	lesson, err := strconv.Atoi(v.Get("lesson"))
	if err != nil || lesson < 1 {
		lesson = 1
	}
	return courseScope{Course: id, Lesson: lesson, Only: v.Get("scope") == "only"}, true
}

func (s courseScope) query() string {
	q := "&course=" + strconv.FormatInt(s.Course, 10) + "&lesson=" + strconv.Itoa(s.Lesson)
	if s.Only {
		q += "&scope=only"
	}
	return q
}

// courseFilter keeps the words of the scope's lessons. The vocabulary drill
// applies it after the known-mark filter, so known words stay skipped.
func (h *Handler) courseFilter(r *http.Request, userID int64, scope courseScope, base practice.WordFilter) (practice.WordFilter, bool, error) {
	if h.courses == nil {
		return nil, false, nil
	}
	c, found, err := h.courses.Course(r.Context(), userID, scope.Course)
	if err != nil || !found {
		return nil, found, err
	}
	keep := map[string]bool{}
	for _, k := range c.Keys(scope.Lesson, scope.Only, domain.CourseEntryKey) {
		keep[k] = true
	}
	return func(pool []domain.Word) []domain.Word {
		if base != nil {
			pool = base(pool)
		}
		kept := make([]domain.Word, 0, len(keep))
		for _, w := range pool {
			if keep[w.ItemKey()] {
				kept = append(kept, w)
			}
		}
		return kept
	}, true, nil
}

// loadCourses loads every course of userID in import order; none without a
// course store.
func (h *Handler) loadCourses(ctx context.Context, userID int64) ([]course.Course, error) {
	return h.textbooks().Courses(ctx, userID)
}

// ownWords is loadOwnWords for a page that still works without them: a failed
// read leaves them out.
func (h *Handler) ownWords(ctx context.Context, userID int64) []domain.Word {
	words, err := h.loadOwnWords(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load a learner's own words", "error", err)
	}
	return words
}

// loadOwnWords returns the learner's textbook words the word list lacks, which
// drill as vocabulary from the textbook's own reading and meaning.
func (h *Handler) loadOwnWords(ctx context.Context, userID int64) ([]domain.Word, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load courses for their own words: %w", err)
	}
	entryByKey := make(map[string]course.Entry)
	for _, c := range courses {
		for _, l := range c.Lessons {
			for _, e := range l.Entries {
				if e.ItemKey != "" {
					continue
				}
				key := domain.CourseEntryKey(e)
				if key == "" {
					continue
				}
				if _, exists := entryByKey[key]; !exists {
					entryByKey[key] = e
				}
			}
		}
	}
	words := domain.OwnWords(courses)
	for i := range words {
		if entry, ok := entryByKey[words[i].ItemKey()]; ok {
			words[i].Audio, words[i].PitchDemoAudio, words[i].PitchDemoText = h.catalog.CourseEntryAudio(entry)
		}
		if words[i].Audio == "" {
			audio, demoAudio, demoText := h.catalog.CourseEntryAudio(course.Entry{Word: words[i].Kanji, Reading: words[i].Kana})
			if audio != "" {
				words[i].Audio = audio
			}
			if words[i].PitchDemoAudio == "" && demoAudio != "" {
				words[i].PitchDemoAudio, words[i].PitchDemoText = demoAudio, demoText
			}
		}
	}
	return words, nil
}

// learnerWordQuiz is the vocabulary quiz, in the request's language, over the word list and the learner's
// own textbook words.
func (h *Handler) learnerWordQuiz(r *http.Request, userID int64) *practice.WordQuiz {
	return h.wordQuiz.With(h.ownWords(r.Context(), userID)).InEnglish(requestLocale(r) == "en")
}

// findWord looks key up in the word list, then among the learner's own
// textbook words.
func (h *Handler) findWord(ctx context.Context, userID int64, key string) (domain.Word, bool) {
	if w, ok := h.catalog.FindWord(key); ok {
		return w, true
	}
	for _, w := range h.ownWords(ctx, userID) {
		if w.ItemKey() == key {
			return w, true
		}
	}
	return domain.Word{}, false
}

// learnedSentences reports whether the learner has learned a course example
// sentence, by item key, from its translation. A history that cannot load
// counts none learned.
func (h *Handler) learnedSentences(ctx context.Context, userID int64) func(key string) bool {
	learned, err := h.scheduler.LearnedKeysIn(ctx, userID, domain.ItemSentence, domain.SentenceCompose)
	if err != nil {
		slog.WarnContext(ctx, "failed to load learned course sentences", "error", err)
	}
	return func(key string) bool {
		_, ok := learned[key]
		return ok
	}
}
