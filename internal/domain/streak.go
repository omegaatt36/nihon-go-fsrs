package domain

import "time"

// dateLayout is the shared learner-local calendar-day format ('YYYY-MM-DD'),
// matching the reminder bot's day semantics and the daily_activity storage.
const dateLayout = "2006-01-02"

// Streak counts the learner's current consecutive active days, computed from
// their active 'YYYY-MM-DD' calendar days in the learner's own location
// (never UTC). The run starts at today if active, else yesterday if
// active, and walks backwards while each previous day is also active. With
// neither today nor yesterday active — or no activity at all — it returns 0.
// days is any set of 'YYYY-MM-DD' strings; duplicates and order are harmless.
// A malformed entry never matches a calendar day and cannot inflate the count.
func Streak(days []string, now time.Time) int {
	active := make(map[string]struct{}, len(days))
	for _, d := range days {
		active[d] = struct{}{}
	}

	start := now.Format(dateLayout)
	if _, ok := active[start]; !ok {
		start = now.AddDate(0, 0, -1).Format(dateLayout)
		if _, ok := active[start]; !ok {
			return 0
		}
	}

	day, err := time.ParseInLocation(dateLayout, start, now.Location())
	if err != nil {
		// Unreachable: start was formatted by us, so it always parses.
		return 0
	}
	count := 0
	for {
		if _, ok := active[day.Format(dateLayout)]; !ok {
			return count
		}
		count++
		day = day.AddDate(0, 0, -1)
	}
}
