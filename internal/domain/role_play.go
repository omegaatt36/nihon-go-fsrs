package domain

import (
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const (
	RolePlayMaxLearnerTurns = 12
	RolePlayMaxLineRunes    = 200
)

type RolePlayScenario struct {
	ID      string
	Partner string
	Setting string
	Goal    string
}

var rolePlayScenarios = []RolePlayScenario{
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
		Partner: "a new classmate at a Japanese language school",
		Setting: "The first day of class. The two sit next to each other before the lesson starts.",
		Goal:    "say their name, where they are from and one thing they like, and ask the classmate the same",
	},
	{
		ID:      "weekend_plans",
		Partner: "a Japanese friend",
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

func RolePlayScenarios() []RolePlayScenario {
	return append([]RolePlayScenario(nil), rolePlayScenarios...)
}

func FindRolePlayScenario(id string) (RolePlayScenario, bool) {
	for _, s := range rolePlayScenarios {
		if s.ID == id {
			return s, true
		}
	}
	return RolePlayScenario{}, false
}

const LessonDialogueScene = "lesson_dialogue"

func DialogueScenario(lines []course.Line) (RolePlayScenario, bool) {
	if len(lines) < 2 {
		return RolePlayScenario{}, false
	}
	return RolePlayScenario{
		ID:      LessonDialogueScene,
		Partner: "the speaker of the first line of the textbook dialogue in Vocabulary.LessonDialogue",
		Setting: "The situation of the textbook dialogue in Vocabulary.LessonDialogue. Open with its first line or one close to it.",
		Goal:    "go through the textbook dialogue, saying the other speaker's lines in their own words",
	}, true
}

const WeakWordsScene = "weak_words"

func WeakWordsScenario() RolePlayScenario {
	return RolePlayScenario{
		ID:      WeakWordsScene,
		Partner: "someone who fits the everyday situation you choose, such as a shop clerk, a classmate or a neighbour",
		Setting: "An everyday situation you choose so that the words in TargetWords come up naturally. Make the situation clear in your first line.",
		Goal:    "use each word in TargetWords at least once in their own lines",
	}
}

type RolePlayRole string

const (
	RolePlayPartner RolePlayRole = "partner"
	RolePlayLearner RolePlayRole = "learner"
)

type RolePlayLine struct {
	Role RolePlayRole `json:"role"`
	Text string       `json:"text"`
}

func ValidRolePlayHistory(lines []RolePlayLine) bool {
	if len(lines)%2 == 0 || len(lines) > 2*RolePlayMaxLearnerTurns-1 {
		return false
	}
	for i, line := range lines {
		want := RolePlayPartner
		if i%2 == 1 {
			want = RolePlayLearner
		}
		if line.Role != want || !ValidRolePlayLine(line.Text) {
			return false
		}
	}
	return true
}

func ValidRolePlayLine(text string) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= RolePlayMaxLineRunes
}
