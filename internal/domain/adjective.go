package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const ItemAdjective study.ItemKind = "adjective"

type AdjClass int

const (
	AdjI AdjClass = iota
	AdjNa
)

func (c AdjClass) Label() string {
	if c == AdjNa {
		return "な形容詞"
	}
	return "い形容詞"
}

type AdjForm string

const (
	AdjNegative     AdjForm = "negative"
	AdjPast         AdjForm = "past"
	AdjPastNegative AdjForm = "past_negative"
	AdjTe           AdjForm = "te"
	AdjAdverb       AdjForm = "adverb"
	AdjConditional  AdjForm = "conditional"
)

var AdjForms = []AdjForm{AdjNegative, AdjPast, AdjPastNegative, AdjTe, AdjAdverb, AdjConditional}

func (f AdjForm) Valid() bool {
	switch f {
	case AdjNegative, AdjPast, AdjPastNegative, AdjTe, AdjAdverb, AdjConditional:
		return true
	default:
		return false
	}
}

func (f AdjForm) Default() AdjForm {
	if f.Valid() {
		return f
	}
	return AdjNegative
}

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

func ClassifyAdjective(w Word) (class AdjClass, ok bool) {
	tag, _, found := strings.Cut(w.Simple, "]")
	if !found || w.Kana == "" || w.Kanji == "" {
		return 0, false
	}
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

func IsAdjective(w Word) bool {
	_, ok := ClassifyAdjective(w)
	return ok
}

var irregularIi = map[string]struct{}{
	"いい":    {},
	"かっこいい": {},
}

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

func ConjugateAdjective(kana string, class AdjClass, form AdjForm) string {
	form = form.Default()
	if class == AdjNa {
		return kana + adjNaSuffix[form]
	}
	return AdjStem(kana, class) + adjISuffix[form]
}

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
