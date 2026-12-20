package domain

import (
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ParseTimezone resolves an IANA zone name such as "Asia/Taipei" (see
// study.ParseTimezone).
func ParseTimezone(name string) (*time.Location, error) {
	return study.ParseTimezone(name)
}

// DefaultTimezone is the process time zone's IANA name, the starting point for
// a learner who has not picked one. A process that never set time.Local (the Go
// runtime then calls it "Local", which is not a name ParseTimezone accepts)
// reports UTC.
func DefaultTimezone() string {
	if name := time.Local.String(); name != "Local" {
		return name
	}
	return "UTC"
}
