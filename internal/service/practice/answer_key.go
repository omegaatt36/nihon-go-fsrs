package practice

import "github.com/omegaatt36/nihon-go-fsrs/internal/domain"

// The Answer methods rebuild the graded part of a question from the item it asked
// about, so a submitted answer is scored against the catalog and never against
// values the client sends back. Options are left empty: only the result is shown.

// Answer returns the question about the kana keyed by hiragana.
func (q *Quiz) Answer(key string, mode domain.Mode, direction domain.Direction) (Question, bool) {
	if !mode.Valid() {
		mode = domain.ModeHiragana
	}
	if !direction.Valid() {
		direction = domain.DirectionForward
	}
	for _, k := range q.kanas {
		if k.ItemKey() != key {
			continue
		}
		mode = k.PracticeMode(mode)
		prompt, answer := kanaPromptAnswer(k, mode, direction)
		return Question{
			Mode:      mode,
			Direction: direction,
			Romaji:    k.Romaji,
			Glyph:     k.Char(mode),
			Prompt:    prompt,
			Answer:    answer,
			Hiragana:  key,
			Audio:     q.kanaAudioFile(key),
		}, true
	}
	return Question{}, false
}

// Answer returns the question about the word keyed by key. stemOnly selects the
// kanji-to-reading variant that asks only for the kanji stem's reading; both
// variants are answered from the catalog, so the flag cannot widen what scores.
func (q *WordQuiz) Answer(key string, direction domain.WordDirection, stemOnly bool) (WordQuestion, bool) {
	direction = direction.Default()
	for _, w := range q.words {
		if w.ItemKey() != key {
			continue
		}
		prompt, answer := wordPromptAnswer(w, direction)
		question := WordQuestion{Direction: direction, Prompt: prompt, Answer: answer, Word: w}
		if direction == domain.WordKanjiReading {
			if affixes, ok := domain.SplitAffixes(w.Kanji, w.Kana); ok {
				question.Affixes = affixes
				if stemOnly && affixes.StemIsKanjiOnly() {
					question.Answer = affixes.Reading
					question.StemOnly = true
				}
			}
		}
		question.Accepted = wordAccepted(w, direction, question.Answer)
		return question, true
	}
	return WordQuestion{}, false
}

// Answer returns the conjugation question about the verb keyed by key.
func (q *VerbQuiz) Answer(key string, form domain.VerbForm) (VerbQuestion, bool) {
	form = form.Default()
	for _, w := range q.verbs {
		if w.ItemKey() != key {
			continue
		}
		if !domain.HasForm(w.Kanji, w.Kana, form) {
			return VerbQuestion{}, false
		}
		class := q.classify(w)
		prompt := w.Kanji
		if prompt == "" {
			prompt = w.Kana
		}
		return VerbQuestion{
			Form:   form,
			Prompt: prompt,
			Answer: domain.Conjugate(w.Kanji, w.Kana, class, form),
			Word:   w,
			Class:  class,
		}, true
	}
	return VerbQuestion{}, false
}

// Answer returns the question about the sentence keyed by key whose text before
// the blank is prefix; a few headwords have more than one sentence.
func (q *ParticleQuiz) Answer(key, prefix string) (ParticleQuestion, bool) {
	for _, s := range q.sentences {
		if s.Key == key && s.Prefix == prefix {
			return ParticleQuestion{Sentence: s, Prompt: s.Prompt(), Answer: s.Answer, Word: q.words[s.Key], Accepted: []string{s.Answer}}, true
		}
	}
	return ParticleQuestion{}, false
}

// Answer returns the question about the sentence keyed by key whose text before
// the blank is prefix; a few headwords have more than one sentence.
func (q *ClozeQuiz) Answer(key, prefix string) (ClozeQuestion, bool) {
	for _, s := range q.sentences {
		if s.Key == key && s.Prefix == prefix {
			return ClozeQuestion{Sentence: s, Prompt: s.Prompt(), Answer: s.Answer, Word: q.words[s.Key], Accepted: clozeAccepted(s.Answer, q.words[s.Key])}, true
		}
	}
	return ClozeQuestion{}, false
}
