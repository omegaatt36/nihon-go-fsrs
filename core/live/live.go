// Package live holds what a study app keeps of a voice conversation with an AI partner, and
// checks a model's report on it against what the learner said.
package live

import (
	"context"
	"time"
)

// MissionPrefix starts the instruction of a conversation that follows a speaking mission.
const MissionPrefix = "Speaking mission: "

// Turn is one line of the transcript. Role is "user" for the learner and "model" for the partner.
type Turn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type Session struct {
	ID                int64     `json:"id"`
	UserID            int64     `json:"user_id"`
	StartedAt         time.Time `json:"started_at"`
	Model             string    `json:"model"`
	SystemInstruction string    `json:"system_instruction"`
	Turns             []Turn    `json:"turns"`
}

type SessionStore interface {
	StartLiveSession(ctx context.Context, userID int64, startedAt time.Time, model, systemInstruction string) (int64, error)
	SaveLiveTranscript(ctx context.Context, userID, id int64, turns []Turn) (ok bool, err error)
	RecentLiveSessions(ctx context.Context, limit int) ([]Session, error)
}
