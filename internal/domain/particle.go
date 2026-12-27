package domain

import "github.com/omegaatt36/nihon-go-fsrs/core/study"

const ItemParticle study.ItemKind = "particle"

const ParticleFill = "fill"

type ParticleSentence struct {
	Key         string
	Level       JLPTLevel
	Prefix      string
	Answer      string
	Suffix      string
	Translation string
}

func (p ParticleSentence) Prompt() string {
	return p.Prefix + "◯" + p.Suffix
}

func (p ParticleSentence) Full() string {
	return p.Prefix + p.Answer + p.Suffix
}

func (p ParticleSentence) ItemKey() string {
	return p.Key
}

var ParticleOptions = []string{
	"は", "が", "を", "に", "で", "へ", "と", "も", "から", "まで",
}
