package domain

import "github.com/omegaatt36/nihon-go-fsrs/jpcourse"

func OrderVocabulary(words []Word) map[string]bool {
	out := make(map[string]bool)
	for _, w := range words {
		if jpcourse.InOrderVocabulary(string(w.Level), w.Kanji) {
			out[w.Kanji] = true
		}
	}
	return out
}
