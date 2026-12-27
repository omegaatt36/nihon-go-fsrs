package domain

import "time"

type Identity struct {
	ID       int64
	UserID   int64
	Issuer   string
	Subject  string
	Label    string
	LinkedAt time.Time
}
