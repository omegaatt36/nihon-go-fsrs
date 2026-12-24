package domain

import (
	"cmp"
	"maps"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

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
	Kanji         []Kanji
	AudioManifest *AudioManifest

	vocabIdx       *VocabIndex
	orderKanaWords map[string]bool
	kanjiWords     map[string][]Word
}

// NewCatalog builds an immutable Catalog and precomputes its lookup indices.
func NewCatalog(words []Word, particles []ParticleSentence, cloze []ClozeSentence, kanaAudio map[string]string, grammar *GrammarCatalog) *Catalog {
	words = MarkFalseFriends(words)
	var audio map[string]string
	if len(kanaAudio) > 0 {
		audio = make(map[string]string, len(kanaAudio))
		maps.Copy(audio, kanaAudio)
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

// WithAudioManifest returns a copy of c carrying the optional audio manifest m.
func (c *Catalog) WithAudioManifest(m *AudioManifest) *Catalog {
	out := *c
	out.AudioManifest = m
	return &out
}

// ExampleAudio returns the versioned audio reference for a Japanese example
// sentence when present in the catalog's audio manifest.
func (c *Catalog) ExampleAudio(jp string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupExample(jp)
	return ref
}

// CounterAudio returns the versioned audio reference for a counter item's written form.
func (c *Catalog) CounterAudio(written string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupCounter(written)
	return ref
}

// GrammarAudio returns the versioned audio reference for a grammar example sentence.
func (c *Catalog) GrammarAudio(pointKey, jp string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupGrammar(pointKey, jp)
	return ref
}

// ReadingAudio returns the versioned audio reference for a graded reading sentence,
// falling back to a matching example sentence clip when no reading clip exists.
func (c *Catalog) ReadingAudio(source, articleID, revision string, idx int, plainJP string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	if ref, ok := c.AudioManifest.LookupReading(source, articleID, revision, idx, plainJP); ok {
		return ref
	}
	ref, _ := c.AudioManifest.LookupExample(plainJP)
	return ref
}

// CourseEntryAudio resolves audio and optional pitch-demo clips for a textbook
// word, preferring entry-specific clips and inheriting matched catalog audio
// only when both share the same spoken kana form.
func (c *Catalog) CourseEntryAudio(e course.Entry) (audio, demoAudio, demoText string) {
	if c == nil {
		return "", "", ""
	}
	var matched Word
	var matchedOK, sameSpoken bool
	if e.ItemKey != "" {
		if w, ok := c.FindWord(e.ItemKey); ok {
			matched, matchedOK = w, true
			sameSpoken = SameSpokenKana(cmp.Or(e.Reading, e.Word), w.Kana)
		}
	}
	var pitch []int
	if sameSpoken {
		pitch = matched.Pitch
	}
	if c.AudioManifest != nil {
		if ref, ok := c.AudioManifest.LookupWord(e.Word, e.Reading, pitch); ok {
			audio = ref
		} else {
			sw, sr := SanitizeAudioKana(e.Word), SanitizeAudioKana(e.Reading)
			if sw != "" || sr != "" {
				if ref, ok := c.AudioManifest.LookupWord(sw, sr, pitch); ok {
					audio = ref
				}
			}
		}
		if ref, text, ok := c.AudioManifest.LookupWordDemo(e.Word, e.Reading, pitch); ok {
			demoAudio, demoText = ref, text
		} else {
			sw, sr := SanitizeAudioKana(e.Word), SanitizeAudioKana(e.Reading)
			if sw != "" || sr != "" {
				if ref, text, ok := c.AudioManifest.LookupWordDemo(sw, sr, pitch); ok {
					demoAudio, demoText = ref, text
				}
			}
		}
	}
	if matchedOK && sameSpoken {
		if audio == "" {
			audio = matched.Audio
		}
		if demoAudio == "" {
			demoAudio, demoText = matched.PitchDemoAudio, matched.PitchDemoText
		}
	}
	return audio, demoAudio, demoText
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
	return NewCatalog(BuiltinWords(), nil, nil, nil, nil)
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
func (c *Catalog) BuildCourse(in course.Import) course.Course {
	return c.VocabIndex().BuildCourse(in)
}

// CourseGrammar returns the grammar points for book up to through (or only
// lesson through when only is true).
func (c *Catalog) CourseGrammar(book course.Course, through int, only bool) []CourseGrammar {
	if c == nil || c.Grammar == nil {
		return nil
	}
	return c.Grammar.CourseGrammar(book, through, only)
}

// OrderKanaWords returns the catalog's N5 kana words used by the word-order
// chunker.
func (c *Catalog) OrderKanaWords() map[string]bool {
	if c == nil {
		return nil
	}
	return c.orderKanaWords
}

// CourseOrders returns word-order drill items for book, enriching chunking
// with the catalog's N5 kana words.
func (c *Catalog) CourseOrders(book course.Course, through int, only bool) []CourseOrder {
	return CourseOrders(book, through, only, c.OrderKanaWords())
}
