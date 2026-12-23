package domain

import "time"

// AccountAccess is what the admin decided about one account. An account the
// admin never touched has none and follows the server's settings.
type AccountAccess struct {
	UserID int64
	// ApprovedAt is when a join request became this account; zero for one that
	// only the allowlist lets in.
	ApprovedAt time.Time
	// SuspendedAt is zero unless the account is shut out, which wins over the
	// allowlist.
	SuspendedAt time.Time
	AI          bool
	Audio       bool
}

// JoinRequest is someone with an outside sign-in, such as Google, who asked to
// use this server. They have no account and no session until it is approved.
type JoinRequest struct {
	ID int64
	// Issuer and Subject identify the person at the provider and never change.
	Issuer  string
	Subject string
	Email   string
	// EmailVerified says the provider vouches that Email is theirs.
	EmailVerified bool
	RequestedAt   time.Time
	// DeclinedAt is zero while the request waits for an answer.
	DeclinedAt time.Time
}

// AccessAction is a decision the admin made about who may use the server.
type AccessAction string

const (
	AccessApprove  AccessAction = "approve"
	AccessDecline  AccessAction = "decline"
	AccessSuspend  AccessAction = "suspend"
	AccessRestore  AccessAction = "restore"
	AccessSignOut  AccessAction = "sign_out"
	AccessAIOn     AccessAction = "ai_on"
	AccessAIOff    AccessAction = "ai_off"
	AccessAudioOn  AccessAction = "audio_on"
	AccessAudioOff AccessAction = "audio_off"
)

// AccessEvent records one such decision.
type AccessEvent struct {
	At      time.Time
	AdminID int64
	Action  AccessAction
	// UserID is zero for a declined request, which never became an account.
	UserID int64
	// Label is the email address of the request that was answered; empty for
	// decisions about an existing account.
	Label string
}
