package domain

import "time"

// ScopeProgressRead lets a token read the learner's progress and nothing else.
const ScopeProgressRead = "progress:read"

// ScopeCardsSuggest lets a token suggest sentence cards. A suggestion waits
// in a list until the learner adds it in the app; the token cannot add a
// card or change progress itself.
const ScopeCardsSuggest = "cards:suggest"

// AccessToken is a credential a learner gave an AI assistant so it can read
// their progress. Only a hash of its secret is stored, so a leaked database
// cannot be replayed.
type AccessToken struct {
	// ID names the token in lists and revocation; it is not the secret.
	ID     string
	UserID int64
	Name   string
	// Scope is space-separated, as in OAuth.
	Scope string
	// ClientID names the OAuth client that holds the token; empty for a
	// personal token the learner copied by hand.
	ClientID  string
	CreatedAt time.Time
	// ExpiresAt is zero for a token that never expires.
	ExpiresAt time.Time
	// LastUsedAt is zero until the token is first used.
	LastUsedAt time.Time
}

// Expired reports whether the token can no longer be used at now.
func (t AccessToken) Expired(now time.Time) bool {
	return !t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt)
}
