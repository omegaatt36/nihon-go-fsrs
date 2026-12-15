package domain

import "strings"

// Catalog bundles the runtime vocabulary, kanji, sentence cloze, kana audio,
// and textbook grammar data injected into the practice engines and HTTP handler.
type Catalog struct {
	Words     []Word
	Particles []ParticleSentence
	Cloze     []ClozeSentence
	KanaAudio map[string]string
	Grammar   *GrammarCatalog
	// OpenGrammar holds the textbook-free grammar points; nil until a data pack
	// supplies their sentences.
	OpenGrammar *OpenGrammar
	// Kanji defaults to StarterKanji; WithKanji replaces it.
	Kanji []Kanji

	vocabIdx       *VocabIndex
	orderKanaWords map[string]bool
	kanjiWords     map[string][]Word
}

// NewCatalog builds an immutable Catalog and precomputes its lookup indices.
func NewCatalog(words []Word, particles []ParticleSentence, cloze []ClozeSentence, kanaAudio map[string]string, grammar *GrammarCatalog) *Catalog {
	var audio map[string]string
	if len(kanaAudio) > 0 {
		audio = make(map[string]string, len(kanaAudio))
		for k, v := range kanaAudio {
			audio[k] = v
		}
	}
	return &Catalog{
		Words:          words,
		Particles:      particles,
		Cloze:          cloze,
		KanaAudio:      audio,
		Grammar:        grammar,
		Kanji:          StarterKanji,
		vocabIdx:       NewVocabIndex(words),
		orderKanaWords: OrderVocabulary(words),
		kanjiWords:     indexKanjiWords(words),
	}
}

// WithKanji returns a copy of c whose kanji pool is kanji.
func (c *Catalog) WithKanji(kanji []Kanji) *Catalog {
	out := *c
	out.Kanji = kanji
	return &out
}

// WithOpenGrammar returns a copy of c whose textbook-free grammar is og.
func (c *Catalog) WithOpenGrammar(og *OpenGrammar) *Catalog {
	out := *c
	out.OpenGrammar = og
	return &out
}

// OpenGrammarDrill returns the textbook-free grammar points that have
// sentences, explained in locale.
func (c *Catalog) OpenGrammarDrill(locale string) []CourseGrammar {
	if c == nil {
		return nil
	}
	return c.OpenGrammar.Grammar(locale)
}

// KanjiExamples returns up to three catalog words spelled with char, easiest first.
func (c *Catalog) KanjiExamples(char string) []Word {
	if c == nil {
		return nil
	}
	return c.kanjiWords[char]
}

// DefaultCatalog returns the built-in starter catalog with no external data
// pack loaded.
func DefaultCatalog() *Catalog {
	return NewCatalog(StarterWords, nil, nil, nil, nil)
}

// VocabIndex returns the precomputed index over Catalog.Words, or nil when c is nil.
func (c *Catalog) VocabIndex() *VocabIndex {
	if c == nil {
		return nil
	}
	return c.vocabIdx
}

// FindWord returns the vocabulary entry matching ItemKey key.
func (c *Catalog) FindWord(key string) (Word, bool) {
	if c == nil {
		return Word{}, false
	}
	return c.vocabIdx.Find(key)
}

// KanaAudioFile returns the clip path relative to the audio root for a
// kana's hiragana key, or empty when no kana audio pack is loaded.
func (c *Catalog) KanaAudioFile(hiragana string) string {
	if c == nil || len(c.KanaAudio) == 0 {
		return ""
	}
	name := c.KanaAudio[hiragana]
	if name == "" || strings.Contains(name, "/") {
		return name
	}
	return "kana/" + name
}

// BuildCourse converts a parsed course file using this catalog's vocabulary index.
func (c *Catalog) BuildCourse(in CourseImport) Course {
	return c.VocabIndex().BuildCourse(in)
}

// CourseGrammar returns the grammar points for course up to through (or only
// lesson through when only is true).
func (c *Catalog) CourseGrammar(course Course, through int, only bool) []CourseGrammar {
	if c == nil || c.Grammar == nil {
		return nil
	}
	return c.Grammar.CourseGrammar(course, through, only)
}

// OrderKanaWords returns the catalog's N5 kana words used by the word-order
// chunker.
func (c *Catalog) OrderKanaWords() map[string]bool {
	if c == nil {
		return nil
	}
	return c.orderKanaWords
}

// CourseOrders returns word-order drill items for course, enriching chunking
// with the catalog's N5 kana words.
func (c *Catalog) CourseOrders(course Course, through int, only bool) []CourseOrder {
	return course.Orders(through, only, c.OrderKanaWords())
}
