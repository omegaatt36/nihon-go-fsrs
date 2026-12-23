package domain

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestRolePlayScenariosAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range RolePlayScenarios() {
		if s.ID == "" || s.Partner == "" || s.Setting == "" || s.Goal == "" || seen[s.ID] {
			t.Errorf("scenario %+v is incomplete or repeated", s)
		}
		seen[s.ID] = true
		if got, ok := FindRolePlayScenario(s.ID); !ok || got != s {
			t.Errorf("FindRolePlayScenario(%q) = %+v, %v", s.ID, got, ok)
		}
	}
	if _, ok := FindRolePlayScenario("missing"); ok {
		t.Error("an unknown scenario was found")
	}
}

func TestDialogueScenario(t *testing.T) {
	if _, ok := DialogueScenario([]course.Line{{Target: "こんにちは。"}}); ok {
		t.Error("a one-line dialogue made a scene")
	}
	s, ok := DialogueScenario([]course.Line{{Speaker: "A", Target: "こんにちは。"}, {Speaker: "B", Target: "こんにちは。"}})
	if !ok || s.ID != LessonDialogueScene || s.Partner == "" || s.Setting == "" || s.Goal == "" {
		t.Errorf("DialogueScenario = %+v, %v, want a complete scene", s, ok)
	}
	if _, ok := FindRolePlayScenario(LessonDialogueScene); ok {
		t.Error("the dialogue scene is in the fixed list, so it could start without a dialogue")
	}
}

func TestValidRolePlayHistory(t *testing.T) {
	partner := RolePlayLine{Role: RolePlayPartner, Text: "いらっしゃいませ。"}
	learner := RolePlayLine{Role: RolePlayLearner, Text: "コーヒーをください。"}
	full := []RolePlayLine{partner}
	for range RolePlayMaxLearnerTurns - 1 {
		full = append(full, learner, partner)
	}
	tests := []struct {
		name  string
		lines []RolePlayLine
		want  bool
	}{
		{"opening only", []RolePlayLine{partner}, true},
		{"last turn left", full, true},
		{"no turn left", append(append([]RolePlayLine{}, full...), learner, partner), false},
		{"empty", nil, false},
		{"learner spoke last", []RolePlayLine{partner, learner}, false},
		{"learner opens", []RolePlayLine{learner}, false},
		{"partner twice", []RolePlayLine{partner, partner, partner}, false},
		{"empty line", []RolePlayLine{{Role: RolePlayPartner}}, false},
		{"long line", []RolePlayLine{{Role: RolePlayPartner, Text: strings.Repeat("あ", RolePlayMaxLineRunes+1)}}, false},
		{"unknown role", []RolePlayLine{{Role: "system", Text: "hi"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidRolePlayHistory(tt.lines); got != tt.want {
				t.Errorf("ValidRolePlayHistory = %v, want %v", got, tt.want)
			}
		})
	}
}
