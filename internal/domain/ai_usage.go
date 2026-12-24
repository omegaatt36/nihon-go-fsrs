package domain

import "context"

// AIFeature names a Gemini-backed feature that has its own daily quota.
type AIFeature string

const (
	AIReading   AIFeature = "reading"
	AIPronounce AIFeature = "pronounce"
	AILive      AIFeature = "live"
	AIExplain   AIFeature = "explain"
	AIMnemonic  AIFeature = "mnemonic"
	AIRolePlay  AIFeature = "role_play"
	AIStory     AIFeature = "story"
)

// DefaultAIDailyLimit is how many calls of feature one learner may make per
// local day when the deployment sets no limit of its own.
func DefaultAIDailyLimit(feature AIFeature) int {
	switch feature {
	case AIReading:
		return 30
	case AIPronounce:
		return 60
	case AILive:
		return 6
	case AIExplain:
		return 50
	case AIMnemonic:
		return 20
	case AIRolePlay:
		return 120
	case AIStory:
		return 20
	default:
		return 0
	}
}

// AIUsageStore counts each learner's Gemini calls per feature and local day,
// so the daily quota survives a restart.
type AIUsageStore interface {
	// ReserveAIUse takes one call from the learner's quota for day (YYYY-MM-DD in
	// their zone). ok is false, and nothing is counted, once limit is used up.
	ReserveAIUse(ctx context.Context, userID int64, feature AIFeature, day string, limit int) (ok bool, err error)
	// ReleaseAIUse returns a call reserved for day whose upstream request failed,
	// so an outage does not use up the learner's quota.
	ReleaseAIUse(ctx context.Context, userID int64, feature AIFeature, day string) error
	// AIUses counts the calls the learner made of feature on day.
	AIUses(ctx context.Context, userID int64, feature AIFeature, day string) (int, error)
}
