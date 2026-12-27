package domain

import "time"

const ScopeProgressRead = "progress:read"

const ScopeCardsSuggest = "cards:suggest"

type AccessToken struct {
	ID         string
	UserID     int64
	Name       string
	Scope      string
	ClientID   string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

func (t AccessToken) Expired(now time.Time) bool {
	return !t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt)
}
