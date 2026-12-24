package webapp

import "strings"

// matchesTyped reports whether a typed answer spells want. A phone keyboard
// capitalizes, doubles spaces and curls apostrophes on its own, so none of
// those is a mistake.
func matchesTyped(picked, want string) bool {
	fold := func(s string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(s), "’", "'")), " ")
	}
	return fold(picked) == fold(want)
}
