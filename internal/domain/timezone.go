package domain

import (
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func ParseTimezone(name string) (*time.Location, error) {
	return study.ParseTimezone(name)
}

func DefaultTimezone() string {
	if name := time.Local.String(); name != "Local" {
		return name
	}
	return "UTC"
}
