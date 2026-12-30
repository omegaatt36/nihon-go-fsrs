package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

var _ live.SessionStore = (*Store)(nil)

func (s *Store) StartLiveSession(ctx context.Context, userID int64, startedAt time.Time, model, systemInstruction string) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO live_sessions(user_id, started_at, model, system_instruction) VALUES(?,?,?,?)`,
		userID, FormatTime(startedAt), model, systemInstruction)
	if err != nil {
		return 0, fmt.Errorf("sqlite: start live session: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("sqlite: live session id: %w", err)
	}
	return id, nil
}

func (s *Store) SaveLiveTranscript(ctx context.Context, userID, id int64, turns []live.Turn) (bool, error) {
	raw, err := json.Marshal(turns)
	if err != nil {
		return false, fmt.Errorf("sqlite: encode live transcript: %w", err)
	}
	var owned int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM live_sessions WHERE id=? AND user_id=?`, id, userID).Scan(&owned); err != nil {
		return false, fmt.Errorf("sqlite: find live session: %w", err)
	}
	if owned == 0 {
		return false, nil
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE live_sessions SET transcript=? WHERE id=? AND user_id=? AND length(transcript)<=length(?)`,
		string(raw), id, userID, string(raw)); err != nil {
		return false, fmt.Errorf("sqlite: save live transcript: %w", err)
	}
	return true, nil
}

func (s *Store) RecentLiveSessions(ctx context.Context, limit int) ([]live.Session, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, started_at, model, system_instruction, transcript FROM live_sessions ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: recent live sessions: %w", err)
	}
	defer rows.Close()
	var out []live.Session
	for rows.Next() {
		var (
			ls         live.Session
			started    string
			transcript string
		)
		if err := rows.Scan(&ls.ID, &ls.UserID, &started, &ls.Model, &ls.SystemInstruction, &transcript); err != nil {
			return nil, fmt.Errorf("sqlite: scan live session: %w", err)
		}
		if ls.StartedAt, err = ParseTime(started); err != nil {
			return nil, fmt.Errorf("sqlite: live session %d started_at: %w", ls.ID, err)
		}
		if err := json.Unmarshal([]byte(transcript), &ls.Turns); err != nil {
			return nil, fmt.Errorf("sqlite: live session %d transcript: %w", ls.ID, err)
		}
		out = append(out, ls)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate live sessions: %w", err)
	}
	return out, nil
}

func (s *Store) PracticedMission(ctx context.Context, userID int64, since time.Time) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM live_sessions
 WHERE user_id=? AND started_at>=? AND system_instruction LIKE ?
 AND EXISTS(SELECT 1 FROM json_each(transcript) WHERE value->>'role'='user' AND trim(value->>'text')!='')
 AND EXISTS(SELECT 1 FROM json_each(transcript) WHERE value->>'role'='model' AND trim(value->>'text')!='')
 )`, userID, FormatTime(since), live.MissionPrefix+"%").Scan(&found)
	if err != nil {
		return false, fmt.Errorf("sqlite: practiced mission: %w", err)
	}
	return found, nil
}
