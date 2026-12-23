package domain

import "time"

// Session is one signed-in browser or installed app. The cookie that proves it
// is stored only as a hash.
type Session struct {
	// ID names the session in lists and revocation; it is not the cookie.
	ID     string
	UserID int64
	// Name is the device as its browser described itself, such as
	// "Chrome · Android".
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
	ExpiresAt  time.Time
	// IdleLimit is how long the session outlives its last use; zero for one
	// with a fixed end.
	IdleLimit time.Duration
}
