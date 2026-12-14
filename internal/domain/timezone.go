package domain

import (
	"fmt"
	"time"
)

// ParseTimezone resolves an IANA zone name such as "Asia/Taipei". The empty
// string and "Local" are rejected: LoadLocation would quietly turn them into UTC
// and the server's zone, neither of which the user chose.
func ParseTimezone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, fmt.Errorf("timezone %q is not an IANA zone name", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q: %w", name, err)
	}
	return loc, nil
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
