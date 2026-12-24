// Package course reads textbook files a learner brings and models the courses
// made from them: lessons with words, example sentences and dialogue, the
// series a book belongs to and how much of a lesson the learner can do. It
// knows no language. An app supplies the checks its language adds
// (LessonRules), the match against its word list (Build) and how an entry is
// keyed (EntryKey).
package course

import "context"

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
	Lessons        []Lesson
}

// Lesson is one stored lesson.
type Lesson struct {
	Number   int
	Title    string
	Entries  []Entry
	Examples []Example
	// Dialogue is the lesson's conversation in order; empty when the course
	// file has none.
	Dialogue []Line
	// VerbForms and AdjForms are the conjugations the lesson teaches; empty
	// when the course file names none.
	VerbForms []string
	AdjForms  []string
}

// Example is one stored example sentence.
type Example struct {
	Target  string
	Meaning string
}

// Line is one stored line of a lesson's dialogue.
type Line struct {
	Speaker string
	Target  string
	Meaning string
}

// Entry is one stored word. ItemKey names the matching item of the app's word
// list, so the word shares that item's progress; empty when the list has no
// entry for it (see EntryKey).
type Entry struct {
	Word    string
	Reading string
	Meaning string
	POS     string
	ItemKey string
}

// Summary is one course in the learner's list.
type Summary struct {
	ID            int64
	Title         string
	CurrentLesson int
	Lessons       int
	Entries       int
	Matched       int
}

// EntryKey returns the progress key an entry drills under, or "" when it
// cannot be drilled. The study language decides it, since an unmatched entry's
// key comes from how the language writes and reads the word.
type EntryKey func(Entry) string

// LastLesson is the highest lesson number of c; 0 without lessons.
func (c Course) LastLesson() int {
	n := 0
	for _, l := range c.Lessons {
		n = max(n, l.Number)
	}
	return n
}

// Keys returns the distinct progress keys of the lessons numbered up to
// through, or only lesson through when only is true, in lesson order.
func (c Course) Keys(through int, only bool, keyOf EntryKey) []string {
	seen := map[string]bool{}
	var keys []string
	for _, l := range c.Lessons {
		if l.Number > through || (only && l.Number != through) {
			continue
		}
		keys = l.appendKeys(keys, seen, keyOf)
	}
	return keys
}

func (l Lesson) appendKeys(keys []string, seen map[string]bool, keyOf EntryKey) []string {
	for _, e := range l.Entries {
		if key := keyOf(e); key != "" && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// Store persists imported courses per learner.
type Store interface {
	// SaveCourse stores a course for userID. A course with the same title keeps
	// its ID and current lesson: replace swaps all its lessons, otherwise only
	// the lessons c holds are replaced. A series or volume c names replaces the
	// stored one; empty and zero keep it. It returns the course ID.
	SaveCourse(ctx context.Context, userID int64, c Course, replace bool) (int64, error)
	// Courses lists userID's courses in import order.
	Courses(ctx context.Context, userID int64) ([]Summary, error)
	// Course loads one of userID's courses; ok is false when it is not theirs.
	Course(ctx context.Context, userID, id int64) (c Course, ok bool, err error)
	// SetCurrentLesson records the lesson the learner has reached and makes
	// the course the most recently set one (see Course.LessonSetOrder).
	SetCurrentLesson(ctx context.Context, userID, id int64, lesson int) (ok bool, err error)
	// DeleteCourse removes one of userID's courses; progress on its words stays.
	DeleteCourse(ctx context.Context, userID, id int64) (ok bool, err error)
}

// Build turns a parsed file into a Course whose first lesson is the current
// one. match returns the item key of the learner's word list that a file word
// is about, or "" when the list has none; a nil match leaves every entry
// unmatched.
func Build(in Import, match func(FileWord) string) Course {
	c := Course{Title: in.Book, Series: in.Series, Volume: in.Volume, CurrentLesson: in.Lessons[0].Lesson}
	for _, l := range in.Lessons {
		lesson := Lesson{Number: l.Lesson, Title: l.Title, VerbForms: l.VerbForms, AdjForms: l.AdjectiveForms}
		for _, w := range l.Words {
			entry := Entry{Word: w.Target, Reading: w.Reading, Meaning: w.Meaning, POS: w.POS}
			if match != nil {
				entry.ItemKey = match(w)
			}
			lesson.Entries = append(lesson.Entries, entry)
		}
		for _, e := range l.Examples {
			lesson.Examples = append(lesson.Examples, Example(e))
		}
		for _, d := range l.Dialogue {
			lesson.Dialogue = append(lesson.Dialogue, Line(d))
		}
		c.Lessons = append(c.Lessons, lesson)
	}
	return c
}
