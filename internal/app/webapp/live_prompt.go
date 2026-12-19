package webapp

import (
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func kindTitleEN(kind domain.ItemKind) string {
	switch kind {
	case domain.ItemVocab:
		return "Vocabulary"
	case domain.ItemVerb:
		return "Verbs"
	case domain.ItemAdjective:
		return "Adjectives"
	case domain.ItemParticle:
		return "Particles"
	case domain.ItemCloze:
		return "Cloze"
	case domain.ItemSentence:
		return "Textbook Sentences"
	case domain.ItemGrammar:
		return "Grammar"
	case domain.ItemOrder:
		return "Word Order"
	case domain.ItemCounter:
		return "Numbers & Counters"
	case domain.ItemKanji:
		return "Kanji"
	default:
		return "Kana"
	}
}

// liveCoachInstruction appends today's study log, written for locale, to the
// Live coach's opening instruction.
func liveCoachInstruction(coach string, d practice.Digest, locale string) string {
	if locale == "en" {
		var b strings.Builder
		b.WriteString(coach)
		fmt.Fprintf(&b, "Today (%s) study log: %d-day streak, %d items currently due for review.\n", d.Day, d.Streak, d.Due)
		if d.ShadowDue > 0 {
			fmt.Fprintf(&b, "%d reading sentences are also due for shadowing.\n", d.ShadowDue)
		}
		if len(d.Items) == 0 {
			b.WriteString("No items practiced yet today; start with casual everyday conversation.\n")
			return b.String()
		}
		b.WriteString("Today's practiced items (format: [Type] Written (standard reading) = gloss; learning and frequently missed items appear first; right/wrong are today's counts):\n")
		for _, it := range d.Items {
			fmt.Fprintf(&b, "- [%s] %s", kindTitleEN(it.Kind), it.Text)
			if it.Meaning != "" {
				fmt.Fprintf(&b, " = %s", it.Meaning)
			}
			if it.Learning {
				b.WriteString("  learning")
			}
			if it.Weak {
				b.WriteString("  weak")
			}
			fmt.Fprintf(&b, "  right %d / wrong %d\n", it.Correct, it.Wrong)
		}
		if d.Omitted > 0 {
			fmt.Fprintf(&b, "(%d more items omitted)\n", d.Omitted)
		}
		return b.String()
	}

	var b strings.Builder
	b.WriteString(coach)
	fmt.Fprintf(&b, "今天（%s）的學習紀錄：連續學習 %d 天，目前待複習 %d 題。\n", d.Day, d.Streak, d.Due)
	if d.ShadowDue > 0 {
		fmt.Fprintf(&b, "另有 %d 句閱讀句子到期，可以跟讀複習。\n", d.ShadowDue)
	}
	if len(d.Items) == 0 {
		b.WriteString("今天還沒練習任何項目，就從日常話題開始。\n")
		return b.String()
	}
	b.WriteString("今天練習的項目（格式：[類型] 寫法（標準讀音） = 英文意思；還在學習中、今天答錯多的排前面；答對／答錯是今天的次數）：\n")
	for _, it := range d.Items {
		fmt.Fprintf(&b, "- [%s] %s", kindTitle(it.Kind), it.Text)
		if it.Meaning != "" {
			fmt.Fprintf(&b, " = %s", it.Meaning)
		}
		if it.Learning {
			b.WriteString("　還在學習中")
		}
		if it.Weak {
			b.WriteString("　標記為弱點")
		}
		fmt.Fprintf(&b, "　答對%d／答錯%d\n", it.Correct, it.Wrong)
	}
	if d.Omitted > 0 {
		fmt.Fprintf(&b, "（另有 %d 個項目未列出）\n", d.Omitted)
	}
	return b.String()
}

// missionInstruction appends the learner's vocabulary to a mission's opening.
func missionInstruction(mission string, d practice.Digest) string {
	var b strings.Builder
	b.WriteString(mission)
	for _, item := range d.Items {
		if item.Kind == domain.ItemVocab {
			fmt.Fprintf(&b, "- %q (%q), weak=%t, misses=%d\n", item.Text, item.Meaning, item.Weak, item.Wrong)
		}
	}
	return b.String()
}
