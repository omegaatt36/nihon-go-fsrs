package domain

import (
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const (
	// RolePlayMaxLearnerTurns ends a scene before its history makes every
	// reply expensive; a learner who wants more starts the scene again.
	RolePlayMaxLearnerTurns = 12
	// RolePlayMaxLineRunes bounds one line of the conversation.
	RolePlayMaxLineRunes = 200
)

// RolePlayScenario is an everyday scene for practicing beginner Japanese.
// Its fields brief the model in English; the page shows its own localized
// title and goal for the ID.
type RolePlayScenario struct {
	ID string
	// Partner is who the model plays.
	Partner string
	Setting string
	// Goal is what the learner tries to get done; the scene ends when they do.
	Goal string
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

// RolePlayScenarios lists every scene in the order the page offers them.
func RolePlayScenarios() []RolePlayScenario {
	return append([]RolePlayScenario(nil), rolePlayScenarios...)
}

// FindRolePlayScenario returns the scene with id.
func FindRolePlayScenario(id string) (RolePlayScenario, bool) {
	for _, s := range rolePlayScenarios {
		if s.ID == id {
			return s, true
		}
	}
	return RolePlayScenario{}, false
}

// LessonDialogueScene is the ID of the scene built from a textbook lesson's
// dialogue rather than from the fixed list.
const LessonDialogueScene = "lesson_dialogue"

// DialogueScenario briefs the model to replay a lesson's dialogue: it plays
// the speaker of the first line and the learner takes the other part. ok is
// false when the dialogue is too short to take turns in. The brief points at
// the dialogue the prompt sends with the vocabulary, so the learner's own text
// never becomes part of it.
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

// WeakWordsScene is the ID of the scene the partner builds around the
// learner's weak words, sent with the prompt as TargetWords.
const WeakWordsScene = "weak_words"

// WeakWordsScenario briefs the model to pick an everyday situation in which
// the target words come up, so words the learner keeps missing are met in a
// new context instead of the drill sentence they were missed in.
func WeakWordsScenario() RolePlayScenario {
	return RolePlayScenario{
		ID:      WeakWordsScene,
		Partner: "someone who fits the everyday situation you choose, such as a shop clerk, a classmate or a neighbour",
		Setting: "An everyday situation you choose so that the words in TargetWords come up naturally. Make the situation clear in your first line.",
		Goal:    "use each word in TargetWords at least once in their own lines",
	}
}

// RolePlayRole says who spoke a line.
type RolePlayRole string

const (
	RolePlayPartner RolePlayRole = "partner"
	RolePlayLearner RolePlayRole = "learner"
)

// RolePlayLine is one line of a scene.
type RolePlayLine struct {
	Role RolePlayRole `json:"role"`
	Text string       `json:"text"`
}

// ValidRolePlayHistory reports whether lines are a scene so far that a new
// learner line may follow: the partner opens, the two take turns, the partner
// spoke last, and the learner still has a turn left.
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

// ValidRolePlayLine reports whether text may be one line of a scene.
func ValidRolePlayLine(text string) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= RolePlayMaxLineRunes
}
