package domain

import "time"

type OAuthGrant struct {
	ID         string
	UserID     int64
	ClientID   string
	ClientName string
	Scope      string
	Resource   string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

func (g OAuthGrant) Expired(now time.Time) bool {
	return !now.Before(g.ExpiresAt)
}
