package domain

import "context"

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

type AIUsageStore interface {
	ReserveAIUse(ctx context.Context, userID int64, feature AIFeature, day string, limit int) (ok bool, err error)
	ReleaseAIUse(ctx context.Context, userID int64, feature AIFeature, day string) error
	AIUses(ctx context.Context, userID int64, feature AIFeature, day string) (int, error)
}
