// Package roleplay holds the scenes a learner can act out with an AI partner, and the limits on
// what they send. The built-in scenes are written in English and fit any language.
package roleplay

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const (
	MaxLearnerTurns = 12
	MaxLineRunes    = 200
)

// Scenario tells the AI who it plays, where, and what the learner has to do.
type Scenario struct {
	ID      string
	Partner string
	Setting string
	Goal    string
	// Texts are what the learner reads about a scene an app brings, by learner language. The web
	// app has those of the built-in scenes.
	Texts map[string]SceneText
}

// SceneText names a scene and its goal for the learner.
type SceneText struct {
	Title string
	Goal  string
}

var rolePlayScenarios = []Scenario{
	{
		ID:      "cafe",
		Partner: "a friendly café clerk",
		Setting: "A small café near a station on a weekday morning. The learner walks up to the counter.",
		Goal:    "order one drink, say whether it is to drink here or take away, and pay",
	},
	{
		ID:      "convenience_store",
		Partner: "a convenience store cashier",
		Setting: "The checkout of a convenience store. The learner brings a lunch box and a bottle of tea.",
		Goal:    "answer whether to warm the lunch box and whether they need a bag, then pay",
	},
	{
		ID:      "directions",
		Partner: "a passer-by on the street",
		Setting: "A busy street corner. The learner is lost and stops someone politely.",
		Goal:    "ask where the station is and understand which way to go and roughly how far it is",
	},
	{
		ID:      "self_intro",
		Partner: "a new classmate at a language school",
		Setting: "The first day of class. The two sit next to each other before the lesson starts.",
		Goal:    "say their name, where they are from and one thing they like, and ask the classmate the same",
	},
	{
		ID:      "weekend_plans",
		Partner: "a friend from class",
		Setting: "Chatting after class on a Thursday afternoon.",
		Goal:    "invite the friend to do something together on the weekend and agree on a day and time",
	},
	{
		ID:      "shopping",
		Partner: "a clerk in a clothing shop",
		Setting: "A clothing shop. The learner is looking at a T-shirt on a shelf.",
		Goal:    "ask the price, ask for another color or size, and decide whether to buy it",
	},
	{
		ID:      "train",
		Partner: "a station attendant at the ticket gate",
		Setting: "A train station. The learner wants to go to a neighboring town.",
		Goal:    "ask which platform the train leaves from and what time the next train is",
	},
}

// Scenarios lists the built-in scenes.
func Scenarios() []Scenario {
	return append([]Scenario(nil), rolePlayScenarios...)
}

// FindScenario finds a scene by its ID.
func FindScenario(scenes []Scenario, id string) (Scenario, bool) {
	for _, s := range scenes {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}

// CheckScenarios reports a scene that lacks a part, repeats an ID, or lacks its text in one of the
// learner languages.
func CheckScenarios(scenes []Scenario, learnerLanguages []string) error {
	seen := map[string]bool{"": true, DialogueScene: true, WeakWordsScene: true}
	for _, s := range scenes {
		if seen[s.ID] {
			return fmt.Errorf("role-play scene %q has no ID of its own", s.ID)
		}
		seen[s.ID] = true
		if s.Partner == "" || s.Setting == "" || s.Goal == "" {
			return fmt.Errorf("role-play scene %q needs a partner, a setting and a goal", s.ID)
		}
		if _, builtin := FindScenario(rolePlayScenarios, s.ID); builtin && s.Texts == nil {
			continue
		}
		for _, l := range learnerLanguages {
			if s.Texts[l].Title == "" || s.Texts[l].Goal == "" {
				return fmt.Errorf("role-play scene %q has no text for learner language %q", s.ID, l)
			}
		}
	}
	if len(scenes) == 0 {
		return errors.New("role-play has no scenes")
	}
	return nil
}

// DialogueScene is the scene that replays the dialogue of a lesson.
const DialogueScene = "lesson_dialogue"

// DialogueScenario needs a dialogue of at least two lines.
func DialogueScenario(lines []course.Line) (Scenario, bool) {
	if len(lines) < 2 {
		return Scenario{}, false
	}
	return Scenario{
		ID:      DialogueScene,
		Partner: "the speaker of the first line of the textbook dialogue in Vocabulary.LessonDialogue",
		Setting: "The situation of the textbook dialogue in Vocabulary.LessonDialogue. Open with its first line or one close to it.",
		Goal:    "go through the textbook dialogue, saying the other speaker's lines in their own words",
	}, true
}

// WeakWordsScene is the scene built around words the learner keeps missing.
const WeakWordsScene = "weak_words"

func WeakWordsScenario() Scenario {
	return Scenario{
		ID:      WeakWordsScene,
		Partner: "someone who fits the everyday situation you choose, such as a shop clerk, a classmate or a neighbour",
		Setting: "An everyday situation you choose so that the words in TargetWords come up naturally. Make the situation clear in your first line.",
		Goal:    "use each word in TargetWords at least once in their own lines",
	}
}

// Role is who said a line.
type Role string

const (
	Partner Role = "partner"
	Learner Role = "learner"
)

type Line struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
}

// ValidHistory reports whether the partner opens, the two take turns, and the learner has a turn
// left.
func ValidHistory(lines []Line) bool {
	if len(lines)%2 == 0 || len(lines) > 2*MaxLearnerTurns-1 {
		return false
	}
	for i, line := range lines {
		want := Partner
		if i%2 == 1 {
			want = Learner
		}
		if line.Role != want || !ValidLine(line.Text) {
			return false
		}
	}
	return true
}

func ValidLine(text string) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= MaxLineRunes
}
