package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits on an imported course. They keep one upload to a textbook's size.
const (
	CourseMaxBytes      = 2 << 20
	CourseMaxLessons    = 300
	CourseMaxEntries    = 10000
	CourseMaxVolume     = 999
	courseMaxTitle      = 100
	courseMaxLessonWord = 1000
	courseMaxExamples   = 200
	courseMaxDialogue   = 100
	courseMaxSpeaker    = 30
	courseMaxField      = 300
)

// CourseFileLesson is one lesson as a learner's file gives it. The same shape
// is a whole file when it names its book, so a textbook can be converted one
// lesson at a time.
type CourseFileLesson struct {
	Book     string              `json:"book,omitempty"`
	Series   string              `json:"series,omitempty"`
	Volume   int                 `json:"volume,omitempty"`
	Lesson   int                 `json:"lesson"`
	Title    string              `json:"title"`
	Words    []CourseFileWord    `json:"words"`
	Examples []CourseFileExample `json:"examples"`
	// Dialogue is the lesson's conversation, line by line in the book's order.
	Dialogue []CourseFileLine `json:"dialogue,omitempty"`
	// VerbForms and AdjectiveForms name the conjugations the lesson teaches,
	// by the drills' form names ("te", "past_negative"). Once a book names
	// any, its conjugation drills keep to the forms taught so far.
	VerbForms      []string `json:"verb_forms,omitempty"`
	AdjectiveForms []string `json:"adjective_forms,omitempty"`
}

// CourseFile is a whole textbook in one file.
type CourseFile struct {
	Book    string             `json:"book"`
	Series  string             `json:"series,omitempty"`
	Volume  int                `json:"volume,omitempty"`
	Lessons []CourseFileLesson `json:"lessons"`
}

// CourseFileWord is one word as the textbook gives it: the written form, its
// kana, the book's gloss and part of speech.
type CourseFileWord struct {
	JA   string `json:"ja"`
	Kana string `json:"kana"`
	ZH   string `json:"zh"`
	POS  string `json:"pos"`
}

// CourseFileExample is one example sentence with its translation.
type CourseFileExample struct {
	JA string `json:"ja"`
	ZH string `json:"zh"`
}

// CourseFileLine is one line of a lesson's dialogue: who says it, the
// Japanese and its translation.
type CourseFileLine struct {
	Speaker string `json:"speaker,omitempty"`
	JA      string `json:"ja"`
	ZH      string `json:"zh,omitempty"`
}

// CourseImport is a parsed, validated upload. Partial is true for a file that
// holds some lessons of a book, which replace only those lessons. Series and
// Volume place the book in a multi-volume series; empty and zero leave that to
// the book's title (see SeriesOf).
type CourseImport struct {
	Book    string
	Series  string
	Volume  int
	Lessons []CourseFileLesson
	Partial bool
}

// ErrCourseInvalid wraps every reason ParseCourse rejects a file.
var ErrCourseInvalid = errors.New("invalid course file")

type CourseFieldError struct {
	Field             string
	Row, Lesson, Item int
	detail            string
}

func (e *CourseFieldError) Error() string { return ErrCourseInvalid.Error() + ": " + e.detail }
func (e *CourseFieldError) Unwrap() error { return ErrCourseInvalid }

// LessonRules validates the parts of a lesson that depend on the language
// being learned. It runs on each lesson after the book's structure is checked
// and its text fields are trimmed, so a file reports its first problem in
// lesson order.
type LessonRules func(l *CourseFileLesson) error

// ParseCourse parses a Japanese course: ParseCourseFor with JapaneseLessonRules.
func ParseCourse(r io.Reader) (CourseImport, error) {
	return ParseCourseFor(r, JapaneseLessonRules)
}

// ParseCourseFor decodes and validates an upload: a whole book ({book, lessons}),
// one lesson ({book, lesson, ...}), a JSON array of lessons of one book, or a
// CSV or TSV table (see parseCourseTable). The series, volume, lessons, words,
// examples and dialogue are checked the same way for every language; rules
// adds the language's own checks and may be nil.
// Lessons come back sorted by number; text fields are trimmed.
func ParseCourseFor(r io.Reader, rules LessonRules) (CourseImport, error) {
	raw, err := io.ReadAll(io.LimitReader(r, CourseMaxBytes+1))
	if err != nil {
		return CourseImport{}, fmt.Errorf("%w: %v", ErrCourseInvalid, err)
	}
	if len(raw) > CourseMaxBytes {
		return CourseImport{}, fmt.Errorf("%w: the file is larger than %d bytes", ErrCourseInvalid, CourseMaxBytes)
	}
	var in CourseImport
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	switch {
	case !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{"):
		lessons, err := parseCourseTable(trimmed)
		if err != nil {
			return CourseImport{}, err
		}
		in = lessons
	case strings.HasPrefix(trimmed, "["):
		var lessons []CourseFileLesson
		if err := decodeStrict(trimmed, &lessons); err != nil {
			return CourseImport{}, err
		}
		in = CourseImport{Lessons: lessons, Partial: true}
		for i, l := range lessons {
			if i == 0 {
				in.Book, in.Series, in.Volume = strings.TrimSpace(l.Book), strings.TrimSpace(l.Series), l.Volume
				continue
			}
			if strings.TrimSpace(l.Book) != in.Book {
				return CourseImport{}, fmt.Errorf("%w: every lesson in one file must name the same book", ErrCourseInvalid)
			}
			if strings.TrimSpace(l.Series) != in.Series || l.Volume != in.Volume {
				return CourseImport{}, fmt.Errorf("%w: every lesson in one file must name the same series and volume", ErrCourseInvalid)
			}
		}
	case hasKey(trimmed, "lessons"):
		var f CourseFile
		if err := decodeStrict(trimmed, &f); err != nil {
			return CourseImport{}, err
		}
		for _, l := range f.Lessons {
			if l.Series != "" || l.Volume != 0 {
				return CourseImport{}, fmt.Errorf("%w: a whole book names its series and volume once, next to book", ErrCourseInvalid)
			}
		}
		in = CourseImport{Book: f.Book, Series: f.Series, Volume: f.Volume, Lessons: f.Lessons}
	default:
		var l CourseFileLesson
		if err := decodeStrict(trimmed, &l); err != nil {
			return CourseImport{}, err
		}
		in = CourseImport{Book: l.Book, Series: l.Series, Volume: l.Volume, Lessons: []CourseFileLesson{l}, Partial: true}
	}
	if err := in.validate(rules); err != nil {
		return CourseImport{}, err
	}
	return in, nil
}

// hasKey reports whether text is a JSON object with the top-level key.
func hasKey(text, key string) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &obj) != nil {
		return false
	}
	_, ok := obj[key]
	return ok
}

func decodeStrict(text string, v any) error {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %w", ErrCourseInvalid, err)
	}
	if dec.More() {
		return fmt.Errorf("%w: trailing data after the JSON value", ErrCourseInvalid)
	}
	return nil
}

func (in *CourseImport) validate(rules LessonRules) error {
	in.Book = strings.TrimSpace(in.Book)
	if in.Book == "" || utf8.RuneCountInString(in.Book) > courseMaxTitle {
		return fmt.Errorf("%w: book must be 1–%d characters", ErrCourseInvalid, courseMaxTitle)
	}
	in.Series = strings.TrimSpace(in.Series)
	if utf8.RuneCountInString(in.Series) > courseMaxTitle {
		return fmt.Errorf("%w: series must be at most %d characters", ErrCourseInvalid, courseMaxTitle)
	}
	if in.Volume < 0 || in.Volume > CourseMaxVolume {
		return &CourseFieldError{Field: "volume", detail: fmt.Sprintf("volume must be between 1 and %d (got %d)", CourseMaxVolume, in.Volume)}
	}
	if len(in.Lessons) == 0 || len(in.Lessons) > CourseMaxLessons {
		return fmt.Errorf("%w: a file needs 1–%d lessons", ErrCourseInvalid, CourseMaxLessons)
	}
	seen := make(map[int]bool, len(in.Lessons))
	entries := 0
	for i := range in.Lessons {
		l := &in.Lessons[i]
		l.Book, l.Series, l.Volume = "", "", 0
		if l.Lesson < 1 || l.Lesson > 9999 || seen[l.Lesson] {
			return &CourseFieldError{Field: "lesson", Lesson: l.Lesson, detail: fmt.Sprintf("lesson numbers must be unique and between 1 and 9999 (got %d)", l.Lesson)}
		}
		seen[l.Lesson] = true
		l.Title = strings.TrimSpace(l.Title)
		if utf8.RuneCountInString(l.Title) > courseMaxTitle {
			return fmt.Errorf("%w: lesson %d title is longer than %d characters", ErrCourseInvalid, l.Lesson, courseMaxTitle)
		}
		if len(l.Words) > courseMaxLessonWord {
			return fmt.Errorf("%w: lesson %d has more than %d words", ErrCourseInvalid, l.Lesson, courseMaxLessonWord)
		}
		if len(l.Examples) > courseMaxExamples {
			return fmt.Errorf("%w: lesson %d has more than %d examples", ErrCourseInvalid, l.Lesson, courseMaxExamples)
		}
		for j := range l.Words {
			w := &l.Words[j]
			w.JA, w.Kana, w.ZH, w.POS = strings.TrimSpace(w.JA), strings.TrimSpace(w.Kana), strings.TrimSpace(w.ZH), strings.TrimSpace(w.POS)
			if w.JA == "" && w.Kana == "" {
				return &CourseFieldError{Field: "words", Lesson: l.Lesson, Item: j + 1, detail: fmt.Sprintf("lesson %d word %d has neither ja nor kana", l.Lesson, j+1)}
			}
			if !fieldsFit(w.JA, w.Kana, w.ZH, w.POS) {
				return fmt.Errorf("%w: lesson %d word %d has a field longer than %d characters", ErrCourseInvalid, l.Lesson, j+1, courseMaxField)
			}
		}
		for j := range l.Examples {
			e := &l.Examples[j]
			e.JA, e.ZH = strings.TrimSpace(e.JA), strings.TrimSpace(e.ZH)
			if e.JA == "" {
				return &CourseFieldError{Field: "examples", Lesson: l.Lesson, Item: j + 1, detail: fmt.Sprintf("lesson %d example %d has no ja", l.Lesson, j+1)}
			}
			if !fieldsFit(e.JA, e.ZH) {
				return fmt.Errorf("%w: lesson %d example %d has a field longer than %d characters", ErrCourseInvalid, l.Lesson, j+1, courseMaxField)
			}
		}
		if err := validDialogue(l); err != nil {
			return err
		}
		if rules != nil {
			if err := rules(l); err != nil {
				return err
			}
		}
		entries += len(l.Words)
	}
	if entries > CourseMaxEntries {
		return fmt.Errorf("%w: a file holds at most %d words", ErrCourseInvalid, CourseMaxEntries)
	}
	sortLessons(in.Lessons)
	return nil
}

// validDialogue trims a lesson's dialogue in place and checks its limits.
func validDialogue(l *CourseFileLesson) error {
	if len(l.Dialogue) > courseMaxDialogue {
		return fmt.Errorf("%w: lesson %d has more than %d dialogue lines", ErrCourseInvalid, l.Lesson, courseMaxDialogue)
	}
	for j := range l.Dialogue {
		d := &l.Dialogue[j]
		d.Speaker, d.JA, d.ZH = strings.TrimSpace(d.Speaker), strings.TrimSpace(d.JA), strings.TrimSpace(d.ZH)
		if d.JA == "" {
			return &CourseFieldError{Field: "dialogue", Lesson: l.Lesson, Item: j + 1, detail: fmt.Sprintf("lesson %d dialogue line %d has no ja", l.Lesson, j+1)}
		}
		if utf8.RuneCountInString(d.Speaker) > courseMaxSpeaker {
			return fmt.Errorf("%w: lesson %d dialogue line %d has a speaker longer than %d characters", ErrCourseInvalid, l.Lesson, j+1, courseMaxSpeaker)
		}
		if !fieldsFit(d.JA, d.ZH) {
			return fmt.Errorf("%w: lesson %d dialogue line %d has a field longer than %d characters", ErrCourseInvalid, l.Lesson, j+1, courseMaxField)
		}
	}
	return nil
}

func fieldsFit(fields ...string) bool {
	for _, f := range fields {
		if utf8.RuneCountInString(f) > courseMaxField {
			return false
		}
	}
	return true
}

func sortLessons(lessons []CourseFileLesson) {
	for i := 1; i < len(lessons); i++ {
		for j := i; j > 0 && lessons[j].Lesson < lessons[j-1].Lesson; j-- {
			lessons[j], lessons[j-1] = lessons[j-1], lessons[j]
		}
	}
}

// Course is an imported textbook as stored for one learner.
type Course struct {
	ID            int64
	Title         string
	CurrentLesson int
	// Series and Volume are what the course file named, empty and zero when
	// it named none; SeriesOf falls back to the title.
	Series string
	Volume int
	// LessonSetOrder grows each time the learner sets a lesson in any of
	// their courses, so the highest one is the book they are in; 0 is never.
	LessonSetOrder int64
	Lessons        []CourseLesson
}

// CourseLesson is one stored lesson.
type CourseLesson struct {
	Number   int
	Title    string
	Entries  []CourseEntry
	Examples []CourseExample
	// Dialogue is the lesson's conversation in order; empty when the course
	// file has none.
	Dialogue []CourseLine
	// VerbForms and AdjForms are the conjugations the lesson teaches; empty
	// when the course file names none.
	VerbForms []VerbForm
	AdjForms  []AdjForm
}

// CourseExample is one stored example sentence.
type CourseExample struct {
	Target  string
	Meaning string
}

// CourseLine is one stored line of a lesson's dialogue.
type CourseLine struct {
	Speaker string
	Target  string
	Meaning string
}

// CourseEntry is one stored word. ItemKey names the matching vocabulary item,
// so the word shares that item's progress, audio and examples; empty when the
// word list has no entry for it, in which case the entry drills as its own word
// (see OwnWord).
type CourseEntry struct {
	Word    string
	Reading string
	Meaning string
	POS     string
	ItemKey string
}

// CourseSummary is one course in the learner's list.
type CourseSummary struct {
	ID            int64
	Title         string
	CurrentLesson int
	Lessons       int
	Entries       int
	Matched       int
}

// CourseKeys returns the distinct item keys of the lessons numbered up to
// through, or only lesson through when only is true, in lesson order.
func (c Course) CourseKeys(through int, only bool) []string {
	seen := map[string]bool{}
	var keys []string
	for _, l := range c.Lessons {
		if l.Number > through || (only && l.Number != through) {
			continue
		}
		for _, e := range l.Entries {
			if key := e.Key(); key != "" && !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	return keys
}

// CourseStore persists imported courses per learner.
type CourseStore interface {
	// SaveCourse stores a course for userID. A course with the same title keeps
	// its ID and current lesson: replace swaps all its lessons, otherwise only
	// the lessons c holds are replaced. A series or volume c names replaces the
	// stored one; empty and zero keep it. It returns the course ID.
	SaveCourse(ctx context.Context, userID int64, c Course, replace bool) (int64, error)
	// Courses lists userID's courses in import order.
	Courses(ctx context.Context, userID int64) ([]CourseSummary, error)
	// Course loads one of userID's courses; ok is false when it is not theirs.
	Course(ctx context.Context, userID, id int64) (c Course, ok bool, err error)
	// SetCurrentLesson records the lesson the learner has reached and makes
	// the course the most recently set one (see Course.LessonSetOrder).
	SetCurrentLesson(ctx context.Context, userID, id int64, lesson int) (ok bool, err error)
	// DeleteCourse removes one of userID's courses; progress on its words stays.
	DeleteCourse(ctx context.Context, userID, id int64) (ok bool, err error)
}

// BuildCourse turns a parsed file into a Course, matching every word against idx
// when idx is non-nil.
func (idx *VocabIndex) BuildCourse(in CourseImport) Course {
	c := Course{Title: in.Book, Series: in.Series, Volume: in.Volume, CurrentLesson: in.Lessons[0].Lesson}
	for _, l := range in.Lessons {
		lesson := CourseLesson{Number: l.Lesson, Title: l.Title}
		for _, f := range l.VerbForms {
			lesson.VerbForms = append(lesson.VerbForms, VerbForm(f))
		}
		for _, f := range l.AdjectiveForms {
			lesson.AdjForms = append(lesson.AdjForms, AdjForm(f))
		}
		for _, w := range l.Words {
			entry := CourseEntry{Word: w.JA, Reading: w.Kana, Meaning: w.ZH, POS: w.POS}
			if word, ok := idx.MatchCourseWord(w.JA, w.Kana, w.POS, w.ZH); ok {
				entry.ItemKey = word.ItemKey()
			}
			lesson.Entries = append(lesson.Entries, entry)
		}
		for _, e := range l.Examples {
			lesson.Examples = append(lesson.Examples, CourseExample{Target: e.JA, Meaning: e.ZH})
		}
		for _, d := range l.Dialogue {
			lesson.Dialogue = append(lesson.Dialogue, CourseLine{Speaker: d.Speaker, Target: d.JA, Meaning: d.ZH})
		}
		c.Lessons = append(c.Lessons, lesson)
	}
	return c
}

// VocabIndex indexes a word catalog by spelling, kana reading, and item key
// for fast textbook matching and browse lookups. A nil *VocabIndex is safe to
// query and matches nothing.
type VocabIndex struct {
	words      []Word
	bySpelling map[string][]int
	byKana     map[string][]int
	byKey      map[string]int
}

// NewVocabIndex builds an immutable index over words.
func NewVocabIndex(words []Word) *VocabIndex {
	idx := &VocabIndex{
		words:      words,
		bySpelling: make(map[string][]int, len(words)),
		byKana:     make(map[string][]int, len(words)),
		byKey:      make(map[string]int, len(words)),
	}
	for i, w := range words {
		for _, s := range append([]string{w.Kanji}, w.Alts...) {
			if s != "" {
				idx.bySpelling[s] = append(idx.bySpelling[s], i)
			}
		}
		idx.byKana[foldKana(w.Kana)] = append(idx.byKana[foldKana(w.Kana)], i)
		key := w.ItemKey()
		if _, exists := idx.byKey[key]; !exists {
			idx.byKey[key] = i
		}
	}
	return idx
}

// Find returns the word with ItemKey key.
func (idx *VocabIndex) Find(key string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	i, ok := idx.byKey[key]
	if !ok {
		return Word{}, false
	}
	return idx.words[i], true
}

// MatchCatalogWord finds the vocabulary entry a textbook word stands for. The
// written form decides first, narrowed by the reading when it has several
// readings (私: わたし, わたくし). A form the list spells differently (子ども
// for 子供) falls back to the reading, but only when that reading belongs to a
// single entry, so a homophone never borrows another word's progress.
func (idx *VocabIndex) MatchCatalogWord(word, reading string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	reading = foldKana(reading)
	written := word
	if written == "" {
		written = reading
	}
	if hits := idx.bySpelling[written]; len(hits) > 0 {
		if len(hits) == 1 {
			return idx.words[hits[0]], true
		}
		var narrowed []int
		for _, i := range hits {
			if reading != "" && foldKana(idx.words[i].Kana) == reading {
				narrowed = append(narrowed, i)
			}
		}
		if len(narrowed) == 1 {
			return idx.words[narrowed[0]], true
		}
		return Word{}, false
	}
	if reading == "" && kanaOnly(word) {
		reading = foldKana(word)
	}
	if reading == "" {
		return Word{}, false
	}
	if hits := idx.byKana[reading]; len(hits) == 1 && sharesKanji(word, idx.words[hits[0]]) {
		return idx.words[hits[0]], true
	}
	return Word{}, false
}

// matchByMeaning settles a textbook word that MatchCatalogWord finds
// ambiguous: a kana-only あげます could be 上げる, 揚げる or 挙げる. Each
// candidate with the word's spelling or reading is scored by how many of the
// textbook gloss's Han characters its own gloss contains (給 for 上げる), and
// the word matches only when one candidate scores highest.
func (idx *VocabIndex) matchByMeaning(word, reading, meaning string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	reading = foldKana(reading)
	written := word
	if written == "" {
		written = reading
	}
	hits := idx.bySpelling[written]
	if len(hits) == 0 {
		if reading == "" && kanaOnly(word) {
			reading = foldKana(word)
		}
		for _, i := range idx.byKana[reading] {
			if sharesKanji(word, idx.words[i]) {
				hits = append(hits, i)
			}
		}
	}
	if len(hits) < 2 {
		return Word{}, false
	}
	var han []rune
	for _, r := range meaning {
		if isHan(r) && !slices.Contains(han, r) {
			han = append(han, r)
		}
	}
	best, bestScore, tied := -1, 0, false
	for _, i := range hits {
		_, gloss, _ := strings.Cut(idx.words[i].Simple, "]")
		score := 0
		for _, r := range han {
			if strings.ContainsRune(gloss, r) {
				score++
			}
		}
		switch {
		case score > bestScore:
			best, bestScore, tied = i, score, false
		case score == bestScore:
			tied = true
		}
	}
	if best < 0 || tied {
		return Word{}, false
	}
	return idx.words[best], true
}

// sharesKanji reports whether a reading-only match is safe: every kanji in
// word appears in one of w's spellings, or the list writes w in kana. It keeps
// 子ども → 子供 and 鞄 → かばん but not 乗る → 載る or 韓国 → 勧告.
func sharesKanji(word string, w Word) bool {
	spellings := append([]string{w.Kanji}, w.Alts...)
	if !strings.ContainsFunc(strings.Join(spellings, ""), isHan) {
		return true
	}
	for _, r := range word {
		if !isHan(r) {
			continue
		}
		found := false
		for _, s := range spellings {
			if strings.ContainsRune(s, r) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func isHan(r rune) bool { return unicode.Is(unicode.Han, r) }

// foldKana maps katakana to hiragana so テレビ and てれび compare equal.
func foldKana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 'ァ' + 'ぁ'
		}
		return r
	}, s)
}

// kanaOnly reports whether s is written in kana only.
func kanaOnly(s string) bool {
	for _, r := range s {
		if !isKana(r) {
			return false
		}
	}
	return s != ""
}
