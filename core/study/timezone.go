package study

import "time"

// DefaultTimezone is the server's own zone, for a learner who has not chosen one.
func DefaultTimezone() string {
	if name := time.Local.String(); name != "Local" {
		return name
	}
	return "UTC"
}
