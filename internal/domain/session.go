package domain

import "time"

type Session struct {
	ID         string
	UserID     int64
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
	ExpiresAt  time.Time
	IdleLimit  time.Duration
}
