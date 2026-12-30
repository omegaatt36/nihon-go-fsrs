package roleplay

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestRolePlayScenariosAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Scenarios() {
		if s.ID == "" || s.Partner == "" || s.Setting == "" || s.Goal == "" || seen[s.ID] {
			t.Errorf("scenario %+v is incomplete or repeated", s)
		}
		seen[s.ID] = true
		if got, ok := FindScenario(s.ID); !ok || got != s {
			t.Errorf("FindScenario(%q) = %+v, %v", s.ID, got, ok)
		}
	}
	if _, ok := FindScenario("missing"); ok {
		t.Error("an unknown scenario was found")
	}
}

func TestDialogueScenario(t *testing.T) {
	if _, ok := DialogueScenario([]course.Line{{Target: "こんにちは。"}}); ok {
		t.Error("a one-line dialogue made a scene")
	}
	s, ok := DialogueScenario([]course.Line{{Speaker: "A", Target: "こんにちは。"}, {Speaker: "B", Target: "こんにちは。"}})
	if !ok || s.ID != DialogueScene || s.Partner == "" || s.Setting == "" || s.Goal == "" {
		t.Errorf("DialogueScenario = %+v, %v, want a complete scene", s, ok)
	}
	if _, ok := FindScenario(DialogueScene); ok {
		t.Error("the dialogue scene is in the fixed list, so it could start without a dialogue")
	}
}

func TestValidRolePlayHistory(t *testing.T) {
	partner := Line{Role: Partner, Text: "いらっしゃいませ。"}
	learner := Line{Role: Learner, Text: "コーヒーをください。"}
	full := []Line{partner}
	for range MaxLearnerTurns - 1 {
		full = append(full, learner, partner)
	}
	tests := []struct {
		name  string
		lines []Line
		want  bool
	}{
		{"opening only", []Line{partner}, true},
		{"last turn left", full, true},
		{"no turn left", append(append([]Line{}, full...), learner, partner), false},
		{"empty", nil, false},
		{"learner spoke last", []Line{partner, learner}, false},
		{"learner opens", []Line{learner}, false},
		{"partner twice", []Line{partner, partner, partner}, false},
		{"empty line", []Line{{Role: Partner}}, false},
		{"long line", []Line{{Role: Partner, Text: strings.Repeat("あ", MaxLineRunes+1)}}, false},
		{"unknown role", []Line{{Role: "system", Text: "hi"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidHistory(tt.lines); got != tt.want {
				t.Errorf("ValidHistory = %v, want %v", got, tt.want)
			}
		})
	}
}
