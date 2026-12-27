package domain

import "time"

type AccountAccess struct {
	UserID      int64
	ApprovedAt  time.Time
	SuspendedAt time.Time
	AI          bool
	Audio       bool
}

type JoinRequest struct {
	ID            int64
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	RequestedAt   time.Time
	DeclinedAt    time.Time
}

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

type AccessEvent struct {
	At      time.Time
	AdminID int64
	Action  AccessAction
	UserID  int64
	Label   string
}
