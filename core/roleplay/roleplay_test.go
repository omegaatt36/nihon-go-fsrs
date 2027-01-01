package roleplay

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestRolePlayScenariosAreComplete(t *testing.T) {
	if err := CheckScenarios(Scenarios(), []string{"en", "zh-TW"}); err != nil {
		t.Error(err)
	}
	for _, s := range Scenarios() {
		if got, ok := FindScenario(Scenarios(), s.ID); !ok || got.Goal != s.Goal {
			t.Errorf("FindScenario(%q) = %+v, %v", s.ID, got, ok)
		}
	}
	if _, ok := FindScenario(Scenarios(), "missing"); ok {
		t.Error("an unknown scenario was found")
	}
}

func TestCheckScenarios(t *testing.T) {
	stall := Scenario{ID: "stall", Partner: "a stall owner", Setting: "A market.", Goal: "buy fruit", Texts: map[string]SceneText{"en": {Title: "At a stall", Goal: "Buy fruit"}}}
	if err := CheckScenarios(append(Scenarios(), stall), []string{"en"}); err != nil {
		t.Errorf("a scene with its text was refused: %v", err)
	}
	unnamed, silent, reserved := stall, stall, stall
	unnamed.Texts, silent.Goal, reserved.ID = nil, "", WeakWordsScene
	for name, scenes := range map[string][]Scenario{
		"none":               {},
		"repeated":           {stall, stall},
		"no text":            {unnamed},
		"no goal":            {silent},
		"ID of a made scene": {reserved},
		"no built-in text":   append(Scenarios(), unnamed),
	} {
		if CheckScenarios(scenes, []string{"en"}) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if CheckScenarios([]Scenario{stall}, []string{"en", "zh-TW"}) == nil {
		t.Error("a scene without a text for every learner language was accepted")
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
	if _, ok := FindScenario(Scenarios(), DialogueScene); ok {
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
