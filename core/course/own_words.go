package course

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// OwnWordsTitle names the course that keeps the words a learner saved one by one. A release that
// does not know of them shows it as a textbook.
const OwnWordsTitle = "我的生字 (My words)"

// MaxOwnWords is how many words a learner can save.
const MaxOwnWords = maxLessonWords

// ErrOwnWordsFull says that the learner already has MaxOwnWords words.
var ErrOwnWordsFull = errors.New("no room for another word")

var errUnchanged = errors.New("nothing to change")

const ownWordsLesson = 1

// OwnWords keeps the words a learner saved one by one, outside their textbooks.
type OwnWords struct {
	Store Store
}

// Words are the learner's words, the first saved first. They belong to no lesson.
func (o OwnWords) Words(ctx context.Context, userID int64) ([]Word, error) {
	c, err := o.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	words := c.Words(ownWordsLesson, false)
	for i := range words {
		words[i].Lesson = 0
	}
	return words, nil
}

// Save adds a word, or changes the one with its key. It returns ErrOwnWordsFull when there is no
// room.
func (o OwnWords) Save(ctx context.Context, userID int64, e Entry) error {
	return o.change(ctx, userID, func(entries []Entry) ([]Entry, error) {
		i := slices.IndexFunc(entries, func(old Entry) bool { return sameOwnWord(old, WordKey(e)) })
		switch {
		case i >= 0:
			entries[i] = e
		case len(entries) >= MaxOwnWords:
			return nil, ErrOwnWordsFull
		default:
			entries = append(entries, e)
		}
		return entries, nil
	})
}

// Remove takes a word off the list. Its progress stays.
func (o OwnWords) Remove(ctx context.Context, userID int64, key string) error {
	return o.change(ctx, userID, func(entries []Entry) ([]Entry, error) {
		kept := slices.DeleteFunc(slices.Clone(entries), func(old Entry) bool { return sameOwnWord(old, key) })
		if len(kept) == len(entries) {
			return nil, errUnchanged
		}
		return kept, nil
	})
}

func sameOwnWord(e Entry, key string) bool {
	return strings.EqualFold(WordKey(e), key)
}

func (o OwnWords) load(ctx context.Context, userID int64) (Course, error) {
	courses, err := o.Store.Courses(ctx, userID)
	if err != nil {
		return Course{}, fmt.Errorf("list courses: %w", err)
	}
	for _, c := range courses {
		if c.Title == OwnWordsTitle {
			full, _, err := o.Store.Course(ctx, userID, c.ID)
			if err != nil {
				return Course{}, fmt.Errorf("load own words: %w", err)
			}
			return full, nil
		}
	}
	return Course{}, nil
}

func (o OwnWords) change(ctx context.Context, userID int64, edit func([]Entry) ([]Entry, error)) error {
	c, err := o.load(ctx, userID)
	if err != nil {
		return err
	}
	lesson := Lesson{Number: ownWordsLesson, Title: OwnWordsTitle}
	if len(c.Lessons) > 0 {
		lesson = c.Lessons[0]
	}
	lesson.Entries, err = edit(lesson.Entries)
	if errors.Is(err, errUnchanged) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := o.Store.SaveCourse(ctx, userID, Course{Title: OwnWordsTitle, CurrentLesson: ownWordsLesson, Lessons: []Lesson{lesson}}, true); err != nil {
		return fmt.Errorf("save own words: %w", err)
	}
	return nil
}

// Textbooks is the store without the course that keeps the learner's own words.
func Textbooks(s Store) Store {
	return textbooks{s}
}

type textbooks struct{ Store }

func (t textbooks) SaveCourse(ctx context.Context, userID int64, c Course, replace bool) (int64, error) {
	if c.Title == OwnWordsTitle {
		return 0, fmt.Errorf("%w: %q is the title of the learner's own words", ErrInvalid, c.Title)
	}
	id, err := t.Store.SaveCourse(ctx, userID, c, replace)
	if err != nil {
		return 0, fmt.Errorf("save textbook: %w", err)
	}
	return id, nil
}

func (t textbooks) Courses(ctx context.Context, userID int64) ([]Summary, error) {
	all, err := t.Store.Courses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list textbooks: %w", err)
	}
	return slices.DeleteFunc(all, func(c Summary) bool { return c.Title == OwnWordsTitle }), nil
}
