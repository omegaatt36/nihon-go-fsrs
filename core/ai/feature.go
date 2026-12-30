package ai

import "context"

// Feature is one use of the model, with limits of its own.
type Feature string

const (
	Reading    Feature = "reading"
	Pronounce  Feature = "pronounce"
	Live       Feature = "live"
	Explain    Feature = "explain"
	Mnemonic   Feature = "mnemonic"
	RolePlay   Feature = "role_play"
	Story      Feature = "story"
	LiveReview Feature = "live_review"
)

// DefaultDailyLimit is how often a learner may use the feature in a day when Options sets no
// limit. It is zero for a feature the app adds.
func DefaultDailyLimit(feature Feature) int {
	switch feature {
	case Reading:
		return 30
	case Pronounce:
		return 60
	case Live:
		return 6
	case Explain:
		return 50
	case Mnemonic:
		return 20
	case RolePlay:
		return 120
	case Story:
		return 20
	default:
		return 0
	}
}

// UsageStore counts uses for each learner, feature and day.
type UsageStore interface {
	ReserveAIUse(ctx context.Context, userID int64, feature Feature, day string, limit int) (ok bool, err error)
	ReleaseAIUse(ctx context.Context, userID int64, feature Feature, day string) error
	AIUses(ctx context.Context, userID int64, feature Feature, day string) (int, error)
}
