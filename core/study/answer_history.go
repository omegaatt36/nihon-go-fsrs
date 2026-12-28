package study

import "time"

type AnswerRecord struct {
	ItemKind   ItemKind
	ItemKey    string
	Direction  string
	AnsweredAt time.Time
	Correct    bool
	InputMode  InputMode
	IsNew      bool
	// PreviousAt is the card's answer before this one, and zero for a new card or
	// extra practice.
	PreviousAt time.Time
}

type DailyAnswerCount struct {
	Day     string
	Total   int
	Correct int
}

type DailyPlan struct {
	NewLimit int
	Timezone string
	// ExtraToday counts the new items the learner asked for on top of NewLimit, for
	// today only.
	ExtraToday int
	Introduced int
	// Saved is false while the learner still runs on the defaults.
	Saved bool
}

func (p DailyPlan) LimitToday() int { return p.NewLimit + p.ExtraToday }

func (p DailyPlan) Spent() bool { return p.Introduced >= p.LimitToday() }
