package domain

import "strings"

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
