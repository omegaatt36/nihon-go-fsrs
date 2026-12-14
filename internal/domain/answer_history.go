package domain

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
}

// DailyAnswerCount is one learner-local calendar day's answer totals.
type DailyAnswerCount struct {
	Day     string
	Total   int
	Correct int
}
