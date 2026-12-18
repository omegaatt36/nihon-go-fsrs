package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.LessonCheckStore = (*Store)(nil)

// SaveLessonCheck keeps the better of the stored and the new score by share
// right, and the time of the first pass.
func (s *Store) SaveLessonCheck(ctx context.Context, userID int64, c domain.LessonCheck, now time.Time) (domain.LessonCheck, error) {
	var passed any
	if domain.LessonCheckPasses(c.Correct, c.Total) {
		passed = formatTime(now)
	}
	var passedAt sql.NullString
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO lesson_checks(user_id, course_id, lesson, correct, total, passed_at, updated_at) VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(user_id, course_id, lesson) DO UPDATE SET
		   correct    = CASE WHEN excluded.correct*lesson_checks.total > lesson_checks.correct*excluded.total THEN excluded.correct ELSE lesson_checks.correct END,
		   total      = CASE WHEN excluded.correct*lesson_checks.total > lesson_checks.correct*excluded.total THEN excluded.total ELSE lesson_checks.total END,
		   passed_at  = COALESCE(lesson_checks.passed_at, excluded.passed_at),
		   updated_at = excluded.updated_at
		 RETURNING correct, total, passed_at`,
		userID, c.CourseID, c.Lesson, c.Correct, c.Total, passed, formatTime(now)).Scan(&c.Correct, &c.Total, &passedAt)
	if err != nil {
		return domain.LessonCheck{}, fmt.Errorf("sqlite: save lesson check: %w", err)
	}
	c.PassedAt = time.Time{}
	if passedAt.Valid {
		if c.PassedAt, err = parseTime(passedAt.String); err != nil {
			return domain.LessonCheck{}, fmt.Errorf("sqlite: lesson check pass time: %w", err)
		}
	}
	return c, nil
}

func (s *Store) LessonChecks(ctx context.Context, userID, courseID int64) (map[int]domain.LessonCheck, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT lesson, correct, total, passed_at FROM lesson_checks WHERE user_id=? AND course_id=?`, userID, courseID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list lesson checks: %w", err)
	}
	defer rows.Close()
	out := make(map[int]domain.LessonCheck)
	for rows.Next() {
		c := domain.LessonCheck{CourseID: courseID}
		var passedAt sql.NullString
		if err := rows.Scan(&c.Lesson, &c.Correct, &c.Total, &passedAt); err != nil {
			return nil, fmt.Errorf("sqlite: scan lesson check: %w", err)
		}
		if passedAt.Valid {
			if c.PassedAt, err = parseTime(passedAt.String); err != nil {
				return nil, fmt.Errorf("sqlite: lesson check pass time: %w", err)
			}
		}
		out[c.Lesson] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list lesson checks: %w", err)
	}
	return out, nil
}
