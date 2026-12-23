package practice

import "slices"

// KeepForm returns form when the book has taught it or names no forms, and
// otherwise the form taught most recently.
func KeepForm[F comparable](form F, taught []F) F {
	if len(taught) == 0 || slices.Contains(taught, form) {
		return form
	}
	return taught[len(taught)-1]
}
