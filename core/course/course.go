package course

import "context"

type Course struct {
	ID             int64
	Title          string
	CurrentLesson  int
	Series         string
	Volume         int
	LessonSetOrder int64
	Lessons        []Lesson
}

type Lesson struct {
	Number    int
	Title     string
	Entries   []Entry
	Examples  []Example
	Dialogue  []Line
	VerbForms []string
	AdjForms  []string
}

type Example struct {
	Target  string
	Meaning string
}

type Line struct {
	Speaker string
	Target  string
	Meaning string
}

type Entry struct {
	Word    string
	Reading string
	Meaning string
	POS     string
	ItemKey string
}

type Summary struct {
	ID            int64
	Title         string
	CurrentLesson int
	Lessons       int
	Entries       int
	Matched       int
}

type EntryKey func(Entry) string

func (c Course) LastLesson() int {
	n := 0
	for _, l := range c.Lessons {
		n = max(n, l.Number)
	}
	return n
}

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

type Store interface {
	SaveCourse(ctx context.Context, userID int64, c Course, replace bool) (int64, error)
	Courses(ctx context.Context, userID int64) ([]Summary, error)
	Course(ctx context.Context, userID, id int64) (c Course, ok bool, err error)
	SetCurrentLesson(ctx context.Context, userID, id int64, lesson int) (ok bool, err error)
	DeleteCourse(ctx context.Context, userID, id int64) (ok bool, err error)
}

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
