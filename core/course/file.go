package course

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits on an imported course. They keep one upload to a textbook's size.
const (
	MaxBytes       = 2 << 20
	MaxLessons     = 300
	MaxEntries     = 10000
	MaxVolume      = 999
	maxTitle       = 100
	maxLessonWords = 1000
	maxExamples    = 200
	maxDialogue    = 100
	maxSpeaker     = 30
	maxField       = 300
)

// FileLesson is one lesson as a learner's file gives it. The same shape
// is a whole file when it names its book, so a textbook can be converted one
// lesson at a time.
type FileLesson struct {
	Book     string        `json:"book,omitempty"`
	Series   string        `json:"series,omitempty"`
	Volume   int           `json:"volume,omitempty"`
	Lesson   int           `json:"lesson"`
	Title    string        `json:"title"`
	Words    []FileWord    `json:"words"`
	Examples []FileExample `json:"examples"`
	// Dialogue is the lesson's conversation, line by line in the book's order.
	Dialogue []FileLine `json:"dialogue,omitempty"`
	// VerbForms and AdjectiveForms name the conjugations the lesson teaches,
	// by the drills' form names ("te", "past_negative"). Once a book names
	// any, its conjugation drills keep to the forms taught so far.
	VerbForms      []string `json:"verb_forms,omitempty"`
	AdjectiveForms []string `json:"adjective_forms,omitempty"`
}

// File is a whole textbook in one file.
type File struct {
	Book    string       `json:"book"`
	Series  string       `json:"series,omitempty"`
	Volume  int          `json:"volume,omitempty"`
	Lessons []FileLesson `json:"lessons"`
}

// FileWord is one word as the textbook gives it: the written form, its
// reading, the book's gloss and part of speech. The JSON names here and below
// come from the first language the format was written for and are kept so
// existing files stay valid.
type FileWord struct {
	Target  string `json:"ja"`
	Reading string `json:"kana"`
	Meaning string `json:"zh"`
	POS     string `json:"pos"`
}

// FileExample is one example sentence with its translation.
type FileExample struct {
	Target  string `json:"ja"`
	Meaning string `json:"zh"`
}

// FileLine is one line of a lesson's dialogue: who says it, what
// they say and its translation.
type FileLine struct {
	Speaker string `json:"speaker,omitempty"`
	Target  string `json:"ja"`
	Meaning string `json:"zh,omitempty"`
}

// Import is a parsed, validated upload. Partial is true for a file that
// holds some lessons of a book, which replace only those lessons. Series and
// Volume place the book in a multi-volume series; empty and zero leave that to
// the book's title (see SeriesOf).
type Import struct {
	Book    string
	Series  string
	Volume  int
	Lessons []FileLesson
	Partial bool
}

// ErrInvalid wraps every reason Parse rejects a file.
var ErrInvalid = errors.New("invalid course file")

// FieldError is a rejection that points at one field of the file, so an app
// can say where the problem is in the learner's language. Row, Lesson and Item
// count from 1 and are 0 where they do not apply.
type FieldError struct {
	Field             string
	Row, Lesson, Item int
	// Detail says what is wrong, in English and with the file's field names.
	Detail string
}

func (e *FieldError) Error() string { return ErrInvalid.Error() + ": " + e.Detail }
func (e *FieldError) Unwrap() error { return ErrInvalid }

// LessonRules validates the parts of a lesson that depend on the language
// being learned. It runs on each lesson after the book's structure is checked
// and its text fields are trimmed, so a file reports its first problem in
// lesson order.
type LessonRules func(l *FileLesson) error

// Parse decodes and validates an upload: a whole book ({book, lessons}),
// one lesson ({book, lesson, ...}), a JSON array of lessons of one book, or a
// CSV or TSV table (see parseTable). The series, volume, lessons, words,
// examples and dialogue are checked the same way for every language; rules
// adds the language's own checks and may be nil.
// Lessons come back sorted by number; text fields are trimmed.
func Parse(r io.Reader, rules LessonRules) (Import, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return Import{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if len(raw) > MaxBytes {
		return Import{}, fmt.Errorf("%w: the file is larger than %d bytes", ErrInvalid, MaxBytes)
	}
	var in Import
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	switch {
	case !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{"):
		lessons, err := parseTable(trimmed)
		if err != nil {
			return Import{}, err
		}
		in = lessons
	case strings.HasPrefix(trimmed, "["):
		var lessons []FileLesson
		if err := decodeStrict(trimmed, &lessons); err != nil {
			return Import{}, err
		}
		in = Import{Lessons: lessons, Partial: true}
		for i, l := range lessons {
			if i == 0 {
				in.Book, in.Series, in.Volume = strings.TrimSpace(l.Book), strings.TrimSpace(l.Series), l.Volume
				continue
			}
			if strings.TrimSpace(l.Book) != in.Book {
				return Import{}, fmt.Errorf("%w: every lesson in one file must name the same book", ErrInvalid)
			}
			if strings.TrimSpace(l.Series) != in.Series || l.Volume != in.Volume {
				return Import{}, fmt.Errorf("%w: every lesson in one file must name the same series and volume", ErrInvalid)
			}
		}
	case hasKey(trimmed, "lessons"):
		var f File
		if err := decodeStrict(trimmed, &f); err != nil {
			return Import{}, err
		}
		for _, l := range f.Lessons {
			if l.Series != "" || l.Volume != 0 {
				return Import{}, fmt.Errorf("%w: a whole book names its series and volume once, next to book", ErrInvalid)
			}
		}
		in = Import{Book: f.Book, Series: f.Series, Volume: f.Volume, Lessons: f.Lessons}
	default:
		var l FileLesson
		if err := decodeStrict(trimmed, &l); err != nil {
			return Import{}, err
		}
		in = Import{Book: l.Book, Series: l.Series, Volume: l.Volume, Lessons: []FileLesson{l}, Partial: true}
	}
	if err := in.validate(rules); err != nil {
		return Import{}, err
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
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if dec.More() {
		return fmt.Errorf("%w: trailing data after the JSON value", ErrInvalid)
	}
	return nil
}

func (in *Import) validate(rules LessonRules) error {
	in.Book = strings.TrimSpace(in.Book)
	if in.Book == "" || utf8.RuneCountInString(in.Book) > maxTitle {
		return fmt.Errorf("%w: book must be 1–%d characters", ErrInvalid, maxTitle)
	}
	in.Series = strings.TrimSpace(in.Series)
	if utf8.RuneCountInString(in.Series) > maxTitle {
		return fmt.Errorf("%w: series must be at most %d characters", ErrInvalid, maxTitle)
	}
	if in.Volume < 0 || in.Volume > MaxVolume {
		return &FieldError{Field: "volume", Detail: fmt.Sprintf("volume must be between 1 and %d (got %d)", MaxVolume, in.Volume)}
	}
	if len(in.Lessons) == 0 || len(in.Lessons) > MaxLessons {
		return fmt.Errorf("%w: a file needs 1–%d lessons", ErrInvalid, MaxLessons)
	}
	seen := make(map[int]bool, len(in.Lessons))
	entries := 0
	for i := range in.Lessons {
		l := &in.Lessons[i]
		l.Book, l.Series, l.Volume = "", "", 0
		if l.Lesson < 1 || l.Lesson > 9999 || seen[l.Lesson] {
			return &FieldError{Field: "lesson", Lesson: l.Lesson, Detail: fmt.Sprintf("lesson numbers must be unique and between 1 and 9999 (got %d)", l.Lesson)}
		}
		seen[l.Lesson] = true
		l.Title = strings.TrimSpace(l.Title)
		if utf8.RuneCountInString(l.Title) > maxTitle {
			return fmt.Errorf("%w: lesson %d title is longer than %d characters", ErrInvalid, l.Lesson, maxTitle)
		}
		if len(l.Words) > maxLessonWords {
			return fmt.Errorf("%w: lesson %d has more than %d words", ErrInvalid, l.Lesson, maxLessonWords)
		}
		if len(l.Examples) > maxExamples {
			return fmt.Errorf("%w: lesson %d has more than %d examples", ErrInvalid, l.Lesson, maxExamples)
		}
		for j := range l.Words {
			w := &l.Words[j]
			w.Target, w.Reading, w.Meaning, w.POS = strings.TrimSpace(w.Target), strings.TrimSpace(w.Reading), strings.TrimSpace(w.Meaning), strings.TrimSpace(w.POS)
			if w.Target == "" && w.Reading == "" {
				return &FieldError{Field: "words", Lesson: l.Lesson, Item: j + 1, Detail: fmt.Sprintf("lesson %d word %d has neither ja nor kana", l.Lesson, j+1)}
			}
			if !fieldsFit(w.Target, w.Reading, w.Meaning, w.POS) {
				return fmt.Errorf("%w: lesson %d word %d has a field longer than %d characters", ErrInvalid, l.Lesson, j+1, maxField)
			}
		}
		for j := range l.Examples {
			e := &l.Examples[j]
			e.Target, e.Meaning = strings.TrimSpace(e.Target), strings.TrimSpace(e.Meaning)
			if e.Target == "" {
				return &FieldError{Field: "examples", Lesson: l.Lesson, Item: j + 1, Detail: fmt.Sprintf("lesson %d example %d has no ja", l.Lesson, j+1)}
			}
			if !fieldsFit(e.Target, e.Meaning) {
				return fmt.Errorf("%w: lesson %d example %d has a field longer than %d characters", ErrInvalid, l.Lesson, j+1, maxField)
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
	if entries > MaxEntries {
		return fmt.Errorf("%w: a file holds at most %d words", ErrInvalid, MaxEntries)
	}
	slices.SortStableFunc(in.Lessons, func(a, b FileLesson) int { return cmp.Compare(a.Lesson, b.Lesson) })
	return nil
}

// validDialogue trims a lesson's dialogue in place and checks its limits.
func validDialogue(l *FileLesson) error {
	if len(l.Dialogue) > maxDialogue {
		return fmt.Errorf("%w: lesson %d has more than %d dialogue lines", ErrInvalid, l.Lesson, maxDialogue)
	}
	for j := range l.Dialogue {
		d := &l.Dialogue[j]
		d.Speaker, d.Target, d.Meaning = strings.TrimSpace(d.Speaker), strings.TrimSpace(d.Target), strings.TrimSpace(d.Meaning)
		if d.Target == "" {
			return &FieldError{Field: "dialogue", Lesson: l.Lesson, Item: j + 1, Detail: fmt.Sprintf("lesson %d dialogue line %d has no ja", l.Lesson, j+1)}
		}
		if utf8.RuneCountInString(d.Speaker) > maxSpeaker {
			return fmt.Errorf("%w: lesson %d dialogue line %d has a speaker longer than %d characters", ErrInvalid, l.Lesson, j+1, maxSpeaker)
		}
		if !fieldsFit(d.Target, d.Meaning) {
			return fmt.Errorf("%w: lesson %d dialogue line %d has a field longer than %d characters", ErrInvalid, l.Lesson, j+1, maxField)
		}
	}
	return nil
}

func fieldsFit(fields ...string) bool {
	for _, f := range fields {
		if utf8.RuneCountInString(f) > maxField {
			return false
		}
	}
	return true
}
