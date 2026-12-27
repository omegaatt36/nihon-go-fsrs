package webapp

import "strings"

func matchesTyped(picked, want string) bool {
	fold := func(s string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(s), "’", "'")), " ")
	}
	return fold(picked) == fold(want)
}
