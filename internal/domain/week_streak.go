package domain

import "time"

// ActiveDaysPerWeek is how many days of a week count it toward a week streak,
// so two days off a week never break one.
const ActiveDaysPerWeek = 5

// WeekStreak is a learner's practice counted by week rather than by day.
type WeekStreak struct {
	// DaysThisWeek counts the active days of the current week, Monday to today.
	DaysThisWeek int
	// Weeks counts the consecutive weeks with at least ActiveDaysPerWeek active
	// days, up to the current one. The current week counts once it has them;
	// until then it is still open, so it neither counts nor ends the run.
	Weeks int
}

// WeeklyStreak counts days, a set of learner-local 'YYYY-MM-DD' active days,
// by the Monday-to-Sunday weeks of now's location.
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

// WeekStart is midnight of the Monday that starts t's week, in t's location.
func WeekStart(t time.Time) time.Time {
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return today.AddDate(0, 0, -DaysIntoWeek(t))
}

// DaysIntoWeek counts the days from Monday to t: 0 on a Monday, 6 on a Sunday.
func DaysIntoWeek(t time.Time) int {
	return (int(t.Weekday()) + 6) % 7
}
