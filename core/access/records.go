package access

import "time"

// Decision is what the admin decided about one account. It wins over the allowlist.
type Decision struct {
	UserID int64
	// ApprovedAt is set for an account let in through a join request.
	ApprovedAt time.Time
	// SuspendedAt is zero unless the account is locked out.
	SuspendedAt time.Time
	AI          bool
	Audio       bool
}

// JoinRequest is a person asking to use the server, known by their account at a sign-in
// provider.
type JoinRequest struct {
	ID      int64
	Issuer  string
	Subject string
	Email   string
	// EmailVerified is false when anyone could have typed that address.
	EmailVerified bool
	RequestedAt   time.Time
	// DeclinedAt is zero while the request waits.
	DeclinedAt time.Time
}

// Action names a change an admin made. The names are stored, so they never change.
type Action string

const (
	ActionApprove  Action = "approve"
	ActionDecline  Action = "decline"
	ActionSuspend  Action = "suspend"
	ActionRestore  Action = "restore"
	ActionSignOut  Action = "sign_out"
	ActionAIOn     Action = "ai_on"
	ActionAIOff    Action = "ai_off"
	ActionAudioOn  Action = "audio_on"
	ActionAudioOff Action = "audio_off"
)

// Event records an Action for the admin to look back on.
type Event struct {
	At      time.Time
	AdminID int64
	Action  Action
	UserID  int64
	// Label is the email of the person a join request was about.
	Label string
}

// Session is one browser signed in to an account.
type Session struct {
	ID     string
	UserID int64
	// Name describes the browser to its owner.
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
	ExpiresAt  time.Time
	// IdleLimit is how long the session lasts without use, or zero if use does not
	// extend it.
	IdleLimit time.Duration
}

// LinkedIdentity ties an account at a sign-in provider to one here.
type LinkedIdentity struct {
	ID       int64
	UserID   int64
	Issuer   string
	Subject  string
	Label    string
	LinkedAt time.Time
}
