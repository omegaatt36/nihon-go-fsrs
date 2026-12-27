package domain

type PushSubscription struct {
	SessionID string
	UserID    int64
	Endpoint  string
	P256dh    []byte
	Auth      []byte
}
