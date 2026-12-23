package domain

import "time"

// Identity is a sign-in at an outside provider, such as Google, that a learner
// linked to their account.
type Identity struct {
	// ID names the link in lists and removal.
	ID     int64
	UserID int64
	// Issuer and Subject identify the person at the provider and never change.
	Issuer  string
	Subject string
	// Label is what the learner recognizes it by, usually an email address.
	Label    string
	LinkedAt time.Time
}
