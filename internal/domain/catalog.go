package domain

import (
	"cmp"
	"maps"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type Catalog struct {
	Words         []Word
	Particles     []ParticleSentence
	Cloze         []ClozeSentence
	KanaAudio     map[string]string
	Grammar       *course.GrammarCatalog
	OpenGrammar   *OpenGrammar
	Kanji         []Kanji
	AudioManifest *AudioManifest

	vocabIdx       *VocabIndex
	orderKanaWords map[string]bool
	kanjiWords     map[string][]Word
}

func NewCatalog(words []Word, particles []ParticleSentence, cloze []ClozeSentence, kanaAudio map[string]string, grammar *course.GrammarCatalog) *Catalog {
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

func (c *Catalog) WithKanji(kanji []Kanji) *Catalog {
	out := *c
	out.Kanji = kanji
	return &out
}

func (c *Catalog) WithOpenGrammar(og *OpenGrammar) *Catalog {
	out := *c
	out.OpenGrammar = og
	return &out
}

func (c *Catalog) WithAudioManifest(m *AudioManifest) *Catalog {
	out := *c
	out.AudioManifest = m
	return &out
}

func (c *Catalog) ExampleAudio(jp string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupExample(jp)
	return ref
}

func (c *Catalog) CounterAudio(written string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupCounter(written)
	return ref
}

func (c *Catalog) GrammarAudio(pointKey, jp string) string {
	if c == nil || c.AudioManifest == nil {
		return ""
	}
	ref, _ := c.AudioManifest.LookupGrammar(pointKey, jp)
	return ref
}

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

func (c *Catalog) OpenGrammarDrill(locale string) []course.CourseGrammar {
	if c == nil {
		return nil
	}
	return c.OpenGrammar.Grammar(locale)
}

func (c *Catalog) KanjiExamples(char string) []Word {
	if c == nil {
		return nil
	}
	return c.kanjiWords[char]
}

func DefaultCatalog() *Catalog {
	return NewCatalog(BuiltinWords(), nil, nil, nil, nil)
}

func (c *Catalog) VocabIndex() *VocabIndex {
	if c == nil {
		return nil
	}
	return c.vocabIdx
}

func (c *Catalog) FindWord(key string) (Word, bool) {
	if c == nil {
		return Word{}, false
	}
	return c.vocabIdx.Find(key)
}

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

func (c *Catalog) BuildCourse(in course.Import) course.Course {
	return c.VocabIndex().BuildCourse(in)
}

func (c *Catalog) CourseGrammar(book course.Course, through int, only bool) []course.CourseGrammar {
	if c == nil || c.Grammar == nil {
		return nil
	}
	return c.Grammar.CourseGrammar(book, through, only)
}

func (c *Catalog) OrderKanaWords() map[string]bool {
	if c == nil {
		return nil
	}
	return c.orderKanaWords
}

func (c *Catalog) CourseOrders(book course.Course, through int, only bool) []jpcourse.CourseOrder {
	return jpcourse.CourseOrders(book, through, only, c.OrderKanaWords())
}
