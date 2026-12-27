package domain

import "github.com/omegaatt36/nihon-go-fsrs/core/study"

const ItemCloze study.ItemKind = "cloze"

const ClozeFill = "fill"

type ClozeSentence struct {
	Key         string
	Level       JLPTLevel
	Prefix      string
	Answer      string
	Suffix      string
	KanjiBlank  bool
	Translation string
}

func (c ClozeSentence) Prompt() string {
	return c.Prefix + "◯" + c.Suffix
}

func (c ClozeSentence) Full() string {
	return c.Prefix + c.Answer + c.Suffix
}

func (c ClozeSentence) ItemKey() string {
	return c.Key
}
