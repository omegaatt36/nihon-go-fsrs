package study

import "time"

// ActiveDaysPerWeek is how many days of practice keep a week in the streak.
const ActiveDaysPerWeek = 5

// WeekStreak is a learner's practice counted in weeks.
type WeekStreak struct {
	DaysThisWeek int
	// Weeks counts consecutive weeks with ActiveDaysPerWeek days. This week joins once it
	// has enough, and until then does not break the streak.
	Weeks int
}

// WeeklyStreak takes days as dates like 2026-12-30 and starts weeks on Monday.
func WeeklyStreak(days []string, now time.Time) WeekStreak {
	active := make(map[string]struct{}, len(days))
	for _, d := range days {
		active[d] = struct{}{}
	}
	monday := WeekStart(now)
	sinceMonday := DaysIntoWeek(now)
	count := func(start time.Time, n int) int {
		total := 0
		for i := range n {
			if _, ok := active[start.AddDate(0, 0, i).Format(dateLayout)]; ok {
				total++
			}
		}
		return total
	}

	s := WeekStreak{DaysThisWeek: count(monday, sinceMonday+1)}
	if s.DaysThisWeek >= ActiveDaysPerWeek {
		s.Weeks = 1
	}
	for week := monday.AddDate(0, 0, -7); count(week, 7) >= ActiveDaysPerWeek; week = week.AddDate(0, 0, -7) {
		s.Weeks++
	}
	return s
}

// WeekStart returns the Monday of the week t falls in, at midnight.
func WeekStart(t time.Time) time.Time {
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return today.AddDate(0, 0, -DaysIntoWeek(t))
}

// DaysIntoWeek is 0 on Monday and 6 on Sunday.
func DaysIntoWeek(t time.Time) int {
	return (int(t.Weekday()) + 6) % 7
}
