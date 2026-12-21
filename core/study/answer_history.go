package study

import "time"

// AnswerRecord is one scored answer from the append-only answer history.
type AnswerRecord struct {
	ItemKind   ItemKind
	ItemKey    string
	Direction  string
	AnsweredAt time.Time
	Correct    bool
	InputMode  InputMode
	IsNew      bool
	// PreviousAt is the card's last answer before this one when this answer
	// was a scheduled review; zero for a new card and for extra practice.
	PreviousAt time.Time
}

// DailyAnswerCount is one learner-local calendar day's answer totals.
type DailyAnswerCount struct {
	Day     string
	Total   int
	Correct int
}

// DailyPlan sets the learner's daily new-item target, shared by every drill.
type DailyPlan struct {
	NewLimit int
	Timezone string
	// Introduced counts the new items reserved today.
	Introduced int
	// Saved is false while the learner still runs on the defaults.
	Saved bool
}
