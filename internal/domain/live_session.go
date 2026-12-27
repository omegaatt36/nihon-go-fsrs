package domain

import (
	"context"
	"time"
)

type LiveTurn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type LiveSession struct {
	ID                int64      `json:"id"`
	UserID            int64      `json:"user_id"`
	StartedAt         time.Time  `json:"started_at"`
	Model             string     `json:"model"`
	SystemInstruction string     `json:"system_instruction"`
	Turns             []LiveTurn `json:"turns"`
}

type LiveSessionStore interface {
	StartLiveSession(ctx context.Context, userID int64, startedAt time.Time, model, systemInstruction string) (int64, error)
	SaveLiveTranscript(ctx context.Context, userID, id int64, turns []LiveTurn) (ok bool, err error)
	RecentLiveSessions(ctx context.Context, limit int) ([]LiveSession, error)
}

const MissionPrefix = "Speaking mission: "
