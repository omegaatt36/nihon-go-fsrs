package domain

import "time"

// OAuthGrant is a learner's standing permission for one AI app, signed in
// through OAuth, to read their progress. The app holds a refresh token for
// the grant and trades it for short-lived access tokens; only the hash of the
// refresh token is stored.
type OAuthGrant struct {
	ID     string
	UserID int64
	// ClientID is the URL of the app's client metadata document.
	ClientID string
	// ClientName is the name the app gave for itself when the learner agreed.
	ClientName string
	// Scope is space-separated, as in OAuth.
	Scope string
	// Resource is the MCP server URL the grant's tokens are for.
	Resource  string
	CreatedAt time.Time
	// ExpiresAt moves forward each time the app uses its refresh token, so a
	// grant only lapses after a long stretch without use.
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

// Expired reports whether the grant can no longer be used at now.
func (g OAuthGrant) Expired(now time.Time) bool {
	return !now.Before(g.ExpiresAt)
}
