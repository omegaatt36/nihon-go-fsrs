package domain

import "strings"

// Hiragana retains the legacy direction keys. Katakana gets independent cards;
// old shared rows cannot reveal which script was originally studied.
func KanaProgressDirection(mode Mode, direction Direction) string {
	if !direction.Valid() {
		direction = DirectionForward
	}
	if mode == ModeKatakana {
		return "katakana:" + string(direction)
	}
	return string(direction)
}

func ParseKanaProgressDirection(value string) (Mode, Direction) {
	mode := ModeHiragana
	if rest, ok := strings.CutPrefix(value, "katakana:"); ok {
		mode, value = ModeKatakana, rest
	}
	direction := Direction(value)
	if !direction.Valid() {
		direction = DirectionForward
	}
	return mode, direction
}
