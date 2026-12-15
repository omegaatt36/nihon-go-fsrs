package domain

import (
	"context"
	"time"
)

// LiveTurn is one utterance of a Live conversation; Role is "user" or "model".
type LiveTurn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// LiveSession is one recorded voice conversation together with the exact
// system instruction it ran under, so a transcript can be read against the
// prompt that produced it.
type LiveSession struct {
	ID                int64      `json:"id"`
	UserID            int64      `json:"user_id"`
	StartedAt         time.Time  `json:"started_at"`
	Model             string     `json:"model"`
	SystemInstruction string     `json:"system_instruction"`
	Turns             []LiveTurn `json:"turns"`
}

// LiveSessionStore persists Live conversations for later prompt tuning.
type LiveSessionStore interface {
	// StartLiveSession records a new conversation with an empty transcript and returns its ID.
	StartLiveSession(ctx context.Context, userID int64, startedAt time.Time, model, systemInstruction string) (int64, error)
	// SaveLiveTranscript replaces the transcript of a session owned by userID. A
	// transcript shorter than the stored one is ignored, so a delayed older
	// upload cannot overwrite a newer one; ok is false when no such session exists.
	SaveLiveTranscript(ctx context.Context, userID, id int64, turns []LiveTurn) (ok bool, err error)
	// RecentLiveSessions returns up to limit sessions, newest first.
	RecentLiveSessions(ctx context.Context, limit int) ([]LiveSession, error)
}

// MissionPrefix identifies scenario sessions in the stored system instruction.
const MissionPrefix = "Speaking mission: "
