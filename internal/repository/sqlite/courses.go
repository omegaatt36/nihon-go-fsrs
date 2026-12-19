package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// SaveCourse stores c for userID in one transaction. Importing a title the
// learner already has keeps the lesson they reached; replace swaps every
// lesson, otherwise only the lessons c holds are replaced.
func (s *Store) SaveCourse(ctx context.Context, userID int64, c domain.Course, replace bool) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("sqlite: begin save course: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM courses WHERE user_id=? AND title=?`, userID, c.Title).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx, `INSERT INTO courses(user_id, title, current_lesson, series, volume) VALUES(?,?,?,?,?)`,
			userID, c.Title, c.CurrentLesson, c.Series, c.Volume)
		if err != nil {
			return 0, fmt.Errorf("sqlite: insert course: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, fmt.Errorf("sqlite: course id: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("sqlite: find course: %w", err)
	case replace:
		if err := deleteCourseContent(ctx, tx, id); err != nil {
			return 0, err
		}
	default:
		for _, l := range c.Lessons {
			if err := deleteLessonContent(ctx, tx, id, l.Number); err != nil {
				return 0, err
			}
		}
	}

	// A lesson file usually leaves the series out, so a blank one keeps
	// what an earlier import stored.
	if _, err := tx.ExecContext(ctx,
		`UPDATE courses SET series = CASE WHEN ?1 <> '' THEN ?1 ELSE series END, volume = CASE WHEN ?2 <> 0 THEN ?2 ELSE volume END WHERE id = ?3`,
		c.Series, c.Volume, id); err != nil {
		return 0, fmt.Errorf("sqlite: update course series: %w", err)
	}

	for _, l := range c.Lessons {
		if _, err := tx.ExecContext(ctx, `INSERT INTO course_lessons(course_id, number, title, verb_forms, adjective_forms) VALUES(?,?,?,?,?)`,
			id, l.Number, l.Title, joinForms(l.VerbForms), joinForms(l.AdjForms)); err != nil {
			return 0, fmt.Errorf("sqlite: insert course lesson: %w", err)
		}
		for i, e := range l.Entries {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO course_entries(course_id, lesson_number, position, word, reading, meaning, pos, item_key) VALUES(?,?,?,?,?,?,?,?)`,
				id, l.Number, i, e.Word, e.Reading, e.Meaning, e.POS, e.ItemKey); err != nil {
				return 0, fmt.Errorf("sqlite: insert course entry: %w", err)
			}
		}
		for i, e := range l.Examples {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO course_examples(course_id, lesson_number, position, ja, zh) VALUES(?,?,?,?,?)`,
				id, l.Number, i, e.Target, e.Meaning); err != nil {
				return 0, fmt.Errorf("sqlite: insert course example: %w", err)
			}
		}
		for i, d := range l.Dialogue {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO course_dialogue(course_id, lesson_number, position, speaker, ja, zh) VALUES(?,?,?,?,?,?)`,
				id, l.Number, i, d.Speaker, d.Target, d.Meaning); err != nil {
				return 0, fmt.Errorf("sqlite: insert course dialogue: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("sqlite: commit save course: %w", err)
	}
	return id, nil
}

func deleteCourseContent(ctx context.Context, tx *sql.Tx, id int64) error {
	for _, table := range []string{"course_dialogue", "course_examples", "course_entries", "course_lessons"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE course_id=?`, id); err != nil {
			return fmt.Errorf("sqlite: clear %s: %w", table, err)
		}
	}
	return nil
}

func deleteLessonContent(ctx context.Context, tx *sql.Tx, id int64, lesson int) error {
	for _, q := range []string{
		`DELETE FROM course_dialogue WHERE course_id=? AND lesson_number=?`,
		`DELETE FROM course_examples WHERE course_id=? AND lesson_number=?`,
		`DELETE FROM course_entries WHERE course_id=? AND lesson_number=?`,
		`DELETE FROM course_lessons WHERE course_id=? AND number=?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id, lesson); err != nil {
			return fmt.Errorf("sqlite: clear course lesson: %w", err)
		}
	}
	return nil
}

// Courses lists userID's courses with their lesson and word counts.
func (s *Store) Courses(ctx context.Context, userID int64) ([]domain.CourseSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT c.id, c.title, c.current_lesson,
       (SELECT count(*) FROM course_lessons l WHERE l.course_id = c.id),
       (SELECT count(*) FROM course_entries e WHERE e.course_id = c.id),
       (SELECT count(*) FROM course_entries e WHERE e.course_id = c.id AND e.item_key <> '')
FROM courses c WHERE c.user_id = ? ORDER BY c.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list courses: %w", err)
	}
	defer rows.Close()
	var out []domain.CourseSummary
	for rows.Next() {
		var c domain.CourseSummary
		if err := rows.Scan(&c.ID, &c.Title, &c.CurrentLesson, &c.Lessons, &c.Entries, &c.Matched); err != nil {
			return nil, fmt.Errorf("sqlite: scan course: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list courses: %w", err)
	}
	return out, nil
}

// Course loads one of userID's courses with every lesson and word.
func (s *Store) Course(ctx context.Context, userID, id int64) (domain.Course, bool, error) {
	c := domain.Course{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT title, current_lesson, series, volume, lesson_set_order FROM courses WHERE id=? AND user_id=?`, id, userID).
		Scan(&c.Title, &c.CurrentLesson, &c.Series, &c.Volume, &c.LessonSetOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Course{}, false, nil
	}
	if err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: find course: %w", err)
	}

	lessons, err := s.db.QueryContext(ctx, `SELECT number, title, verb_forms, adjective_forms FROM course_lessons WHERE course_id=? ORDER BY number`, id)
	if err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course lessons: %w", err)
	}
	index := map[int]int{}
	for lessons.Next() {
		var (
			l                   domain.CourseLesson
			verbForms, adjForms string
		)
		if err := lessons.Scan(&l.Number, &l.Title, &verbForms, &adjForms); err != nil {
			lessons.Close()
			return domain.Course{}, false, fmt.Errorf("sqlite: scan course lesson: %w", err)
		}
		l.VerbForms = splitForms[domain.VerbForm](verbForms)
		l.AdjForms = splitForms[domain.AdjForm](adjForms)
		index[l.Number] = len(c.Lessons)
		c.Lessons = append(c.Lessons, l)
	}
	lessons.Close()
	if err := lessons.Err(); err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course lessons: %w", err)
	}

	entries, err := s.db.QueryContext(ctx,
		`SELECT lesson_number, word, reading, meaning, pos, item_key FROM course_entries WHERE course_id=? ORDER BY lesson_number, position`, id)
	if err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course entries: %w", err)
	}
	defer entries.Close()
	for entries.Next() {
		var (
			number int
			e      domain.CourseEntry
		)
		if err := entries.Scan(&number, &e.Word, &e.Reading, &e.Meaning, &e.POS, &e.ItemKey); err != nil {
			return domain.Course{}, false, fmt.Errorf("sqlite: scan course entry: %w", err)
		}
		if i, ok := index[number]; ok {
			c.Lessons[i].Entries = append(c.Lessons[i].Entries, e)
		}
	}
	if err := entries.Err(); err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course entries: %w", err)
	}

	examples, err := s.db.QueryContext(ctx,
		`SELECT lesson_number, ja, zh FROM course_examples WHERE course_id=? ORDER BY lesson_number, position`, id)
	if err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course examples: %w", err)
	}
	defer examples.Close()
	for examples.Next() {
		var (
			number int
			e      domain.CourseExample
		)
		if err := examples.Scan(&number, &e.Target, &e.Meaning); err != nil {
			return domain.Course{}, false, fmt.Errorf("sqlite: scan course example: %w", err)
		}
		if i, ok := index[number]; ok {
			c.Lessons[i].Examples = append(c.Lessons[i].Examples, e)
		}
	}
	if err := examples.Err(); err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course examples: %w", err)
	}

	dialogue, err := s.db.QueryContext(ctx,
		`SELECT lesson_number, speaker, ja, zh FROM course_dialogue WHERE course_id=? ORDER BY lesson_number, position`, id)
	if err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course dialogue: %w", err)
	}
	defer dialogue.Close()
	for dialogue.Next() {
		var (
			number int
			d      domain.CourseLine
		)
		if err := dialogue.Scan(&number, &d.Speaker, &d.Target, &d.Meaning); err != nil {
			return domain.Course{}, false, fmt.Errorf("sqlite: scan course dialogue: %w", err)
		}
		if i, ok := index[number]; ok {
			c.Lessons[i].Dialogue = append(c.Lessons[i].Dialogue, d)
		}
	}
	if err := dialogue.Err(); err != nil {
		return domain.Course{}, false, fmt.Errorf("sqlite: course dialogue: %w", err)
	}
	return c, true, nil
}

// SetCurrentLesson records the lesson the learner has reached in one of their
// courses and makes it the course they set most recently.
func (s *Store) SetCurrentLesson(ctx context.Context, userID, id int64, lesson int) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
UPDATE courses SET current_lesson = ?1,
       lesson_set_order = (SELECT COALESCE(MAX(lesson_set_order), 0) + 1 FROM courses WHERE user_id = ?3)
WHERE id = ?2 AND user_id = ?3`, lesson, id, userID)
	if err != nil {
		return false, fmt.Errorf("sqlite: set current lesson: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: set current lesson: %w", err)
	}
	return n > 0, nil
}

// DeleteCourse removes one of userID's courses and its words. Progress on the
// matched vocabulary items stays, because the vocabulary drill shares it.
func (s *Store) DeleteCourse(ctx context.Context, userID, id int64) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("sqlite: begin delete course: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM courses WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete course: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if err := deleteCourseContent(ctx, tx, id); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM lesson_checks WHERE course_id=? AND user_id=?`, id, userID); err != nil {
		return false, fmt.Errorf("sqlite: delete course lesson checks: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("sqlite: commit delete course: %w", err)
	}
	return true, nil
}

// joinForms stores conjugation form names space-separated.
func joinForms[F ~string](forms []F) string {
	parts := make([]string, len(forms))
	for i, f := range forms {
		parts[i] = string(f)
	}
	return strings.Join(parts, " ")
}

func splitForms[F ~string](stored string) []F {
	var forms []F
	for _, f := range strings.Fields(stored) {
		forms = append(forms, F(f))
	}
	return forms
}
