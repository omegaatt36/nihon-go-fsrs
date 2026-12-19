package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemAdjective tracks the adjective-conjugation drill, keyed by Word.ItemKey
// like ItemVerb. Each form is its own direction.
const ItemAdjective study.ItemKind = "adjective"

// AdjClass is how an adjective conjugates: い形容詞 (高い → 高くない) or
// な形容詞 (静か → 静かじゃない).
type AdjClass int

const (
	// AdjI is the い-adjective pattern: たかい → たかくない/たかかった.
	AdjI AdjClass = iota
	// AdjNa is the な-adjective pattern: しずか → しずかじゃない/しずかだった.
	AdjNa
)

// Label names c for the drill's result, so the learner sees which pattern
// the word follows (きれい is a な-adjective despite its final い).
func (c AdjClass) Label() string {
	if c == AdjNa {
		return "な形容詞"
	}
	return "い形容詞"
}

// AdjForm selects one conjugated form of the adjective drill. It is a string so it
// round-trips through a URL query parameter like VerbForm.
type AdjForm string

const (
	// AdjNegative is the plain negative: たかくない, しずかじゃない.
	AdjNegative AdjForm = "negative"
	// AdjPast is the plain past: たかかった, しずかだった.
	AdjPast AdjForm = "past"
	// AdjPastNegative is the plain past negative: たかくなかった, しずかじゃなかった.
	AdjPastNegative AdjForm = "past_negative"
	// AdjTe is the connective form: たかくて, しずかで.
	AdjTe AdjForm = "te"
	// AdjAdverb is the adverbial form: たかく, しずかに.
	AdjAdverb AdjForm = "adverb"
	// AdjConditional is the conditional: たかければ, しずかなら.
	AdjConditional AdjForm = "conditional"
)

// AdjForms lists every drilled adjective form, in teaching order.
var AdjForms = []AdjForm{AdjNegative, AdjPast, AdjPastNegative, AdjTe, AdjAdverb, AdjConditional}

// Valid reports whether f is a drilled form.
func (f AdjForm) Valid() bool {
	switch f {
	case AdjNegative, AdjPast, AdjPastNegative, AdjTe, AdjAdverb, AdjConditional:
		return true
	default:
		return false
	}
}

// Default returns f when valid, AdjNegative otherwise, so a bad query never fails the UI.
func (f AdjForm) Default() AdjForm {
	if f.Valid() {
		return f
	}
	return AdjNegative
}

// Label returns the learner-facing name of f.
func (f AdjForm) Label() string {
	switch f {
	case AdjNegative:
		return "否定形"
	case AdjPast:
		return "過去形"
	case AdjPastNegative:
		return "過去否定形"
	case AdjTe:
		return "て形"
	case AdjAdverb:
		return "副詞形"
	case AdjConditional:
		return "條件形"
	default:
		return ""
	}
}

// ClassifyAdjective reports the conjugation class of w from its deck part-of-speech
// tag, or ok=false when w is not a drillable adjective. The tag decides the class,
// never the final kana: きれい and 嫌い are な-adjectives.
func ClassifyAdjective(w Word) (class AdjClass, ok bool) {
	tag, _, found := strings.Cut(w.Simple, "]")
	if !found || w.Kana == "" || w.Kanji == "" {
		return 0, false
	}
	// Headwords with bracketed variant spellings (うっとうしい【鬱陶しい】) would print the brackets as the prompt.
	if strings.ContainsAny(w.Kanji+w.Kana, "【】「」（）()～〜・ ") {
		return 0, false
	}
	switch {
	case strings.Contains(tag, "イ形") || strings.Contains(tag, "ィ形") || hasPOSToken(tag, "i-adj"):
		if !strings.HasSuffix(w.Kana, "い") || !strings.HasSuffix(w.Kanji, "い") {
			return 0, false
		}
		return AdjI, true
	case strings.Contains(tag, "ナ形") || hasPOSToken(tag, "na-adj"):
		return AdjNa, true
	default:
		return 0, false
	}
}

// IsAdjective reports whether w belongs to the adjective drill's pool.
func IsAdjective(w Word) bool {
	_, ok := ClassifyAdjective(w)
	return ok
}

// irregularIi lists the いい adjectives, which conjugate from the older よい: よくない, not いくない.
// かわいい is a regular い-adjective and stays out.
var irregularIi = map[string]struct{}{
	"いい":    {},
	"かっこいい": {},
}

// AdjStem returns the kana the endings attach to: the reading without its final い for
// い-adjectives (いい → よ), and the whole reading for な-adjectives.
func AdjStem(kana string, class AdjClass) string {
	if class == AdjNa {
		return kana
	}
	if _, ok := irregularIi[kana]; ok {
		return strings.TrimSuffix(kana, "いい") + "よ"
	}
	return strings.TrimSuffix(kana, "い")
}

var adjISuffix = map[AdjForm]string{
	AdjNegative:     "くない",
	AdjPast:         "かった",
	AdjPastNegative: "くなかった",
	AdjTe:           "くて",
	AdjAdverb:       "く",
	AdjConditional:  "ければ",
}

var adjNaSuffix = map[AdjForm]string{
	AdjNegative:     "じゃない",
	AdjPast:         "だった",
	AdjPastNegative: "じゃなかった",
	AdjTe:           "で",
	AdjAdverb:       "に",
	AdjConditional:  "なら",
}

// ConjugateAdjective returns the kana of form for an adjective read kana in class.
func ConjugateAdjective(kana string, class AdjClass, form AdjForm) string {
	form = form.Default()
	if class == AdjNa {
		return kana + adjNaSuffix[form]
	}
	return AdjStem(kana, class) + adjISuffix[form]
}

// AdjAlternatives lists other correct spellings of form that the drill does not teach
// (ではない beside じゃない), so they are never offered as wrong answers.
func AdjAlternatives(kana string, class AdjClass, form AdjForm) []string {
	if class != AdjNa {
		return nil
	}
	switch form.Default() {
	case AdjNegative:
		return []string{kana + "ではない"}
	case AdjPastNegative:
		return []string{kana + "ではなかった"}
	case AdjConditional:
		return []string{kana + "ならば", kana + "であれば", kana + "だったら"}
	default:
		return nil
	}
}
