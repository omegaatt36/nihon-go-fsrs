package domain

// PushSubscription is where one signed-in device receives browser
// notifications.
type PushSubscription struct {
	// SessionID is the Session of the device; the subscription ends with it.
	SessionID string
	UserID    int64
	Endpoint  string
	P256dh    []byte
	Auth      []byte
}
