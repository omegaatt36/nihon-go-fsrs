package domain

import "time"

const ActiveDaysPerWeek = 5

type WeekStreak struct {
	DaysThisWeek int
	Weeks        int
}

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

func WeekStart(t time.Time) time.Time {
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return today.AddDate(0, 0, -DaysIntoWeek(t))
}

func DaysIntoWeek(t time.Time) int {
	return (int(t.Weekday()) + 6) % 7
}
