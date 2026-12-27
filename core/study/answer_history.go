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
	PreviousAt time.Time
}

type DailyAnswerCount struct {
	Day     string
	Total   int
	Correct int
}

type DailyPlan struct {
	NewLimit   int
	Timezone   string
	ExtraToday int
	Introduced int
	Saved      bool
}

func (p DailyPlan) LimitToday() int { return p.NewLimit + p.ExtraToday }

func (p DailyPlan) Spent() bool { return p.Introduced >= p.LimitToday() }
