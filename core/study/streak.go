package study

import "time"

const dateLayout = "2006-01-02"

// Streak counts consecutive days up to now, or up to yesterday when today has no practice
// yet. Days are dates like 2026-12-30.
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
