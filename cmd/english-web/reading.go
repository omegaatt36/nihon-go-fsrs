package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const (
	readingRunesPerMinute = 700
	readingTitleLength    = 48
	maxPhraseWords        = 5
)

var (
	webAddress  = regexp.MustCompile(`\S+(?:://|@)\S+|\S+\.(?:com|org|net|io|dev|tw)\b\S*`)
	englishWord = regexp.MustCompile(`[A-Za-z]+(?:['’][A-Za-z]+)*`)
	contraction = regexp.MustCompile(`(?:n['’]t|['’](?:s|re|ve|ll|d|m))$`)
)

var grammarWords = wordSet(`a an the i you he she it we they me him her us them my your his its our their mine yours hers ours theirs
	this that these those who whom whose which what where when why how if unless although though because since while until as than
	and or but nor so yet for of to in on at by from with without within into onto upon about above below under over between among
	through during before after against toward towards across along around behind beyond beside besides despite except per via
	not no none nobody nothing nowhere each every either neither both all any some such same other another others
	someone something somewhere anyone anything everyone everything everybody anybody somebody
	is am are was were be been being do does did done have has had having can could will would shall should may might must ought let
	however therefore also too very just only even ever never again there here then now once more most less least much many few
	myself yourself himself herself itself ourselves themselves yourselves cannot ca wo ain off out up down`)

func wordSet(list string) map[string]bool {
	set := map[string]bool{}
	for word := range strings.FieldsSeq(list) {
		set[word] = true
	}
	return set
}

func ownEnglishTexts(h webpart.Host, store learner.OwnTextStore, courses course.Store) passage.OwnPage {
	words := passage.StudyWords{
		Host: h, Own: course.OwnWords{Store: courses},
		Reading: func(word string) string { return openDictionary().entries[strings.ToLower(word)].ipa },
	}
	return passage.OwnPage{
		Host: h, Study: &words,
		Texts: passage.OwnTexts{
			Host: h, Store: store, Split: splitEnglish, Problem: notEnglish,
			PerMinute: readingRunesPerMinute, TitleLength: readingTitleLength,
		},
		Words: func(ctx context.Context, userID int64, sentence string) ([]passage.Word, error) {
			textbook, own, err := words.Words(ctx, userID)
			if err != nil {
				return nil, fmt.Errorf("load the learner's words: %w", err)
			}
			known, _ := h.WordProgress(ctx, userID)
			var views []passage.Word
			for _, w := range textbook {
				views = append(views, words.View(w, false, known))
			}
			for _, w := range own {
				views = append(views, words.View(w, true, known))
			}
			return wordFinder{openDictionary(), wordForms(views)}.find(sentence), nil
		},
	}
}

func notEnglish(r *http.Request, text string) string {
	letters, latin := 0, 0
	for _, c := range text {
		if unicode.IsLetter(c) {
			letters++
			if c < utf8.RuneSelf {
				latin++
			}
		}
	}
	if latin > 0 && latin*2 >= letters {
		return ""
	}
	return webpart.LocaleText(r, "Paste a text in English.", "請貼上英文文章，這段文字大部分不是英文。")
}

func wordForms(words []passage.Word) map[string]passage.Word {
	forms := map[string]passage.Word{}
	for _, w := range words {
		for _, form := range englishForms(strings.ToLower(w.Text)) {
			if _, taken := forms[form.Text]; !taken || form.Name == "" {
				forms[form.Text] = w
			}
		}
	}
	return forms
}

type token struct {
	text       string
	start, end int
}

func (t token) capital() bool { return t.text[0] >= 'A' && t.text[0] <= 'Z' }

func sentenceTokens(sentence string) []token {
	sentence = webAddress.ReplaceAllStringFunc(sentence, func(s string) string { return strings.Repeat(" ", len(s)) })
	var tokens []token
	for _, at := range englishWord.FindAllStringIndex(sentence, -1) {
		text := sentence[at[0]:at[1]]
		if short := contraction.FindString(text); len(short) < len(text) {
			text = strings.TrimSuffix(text, short)
		}
		tokens = append(tokens, token{text, at[0], at[1]})
	}
	return tokens
}

type wordFinder struct {
	dictionary englishDictionary
	studied    map[string]passage.Word
}

func (f wordFinder) find(sentence string) []passage.Word {
	tokens := sentenceTokens(sentence)
	var out []passage.Word
	seen := map[string]bool{}
	for i := 0; i < len(tokens); {
		n, words := f.at(sentence, tokens, i)
		for _, w := range words {
			if !seen[w.Text] {
				seen[w.Text] = true
				w.Surface = sentence[tokens[i].start:tokens[i+n-1].end]
				out = append(out, w)
			}
		}
		i += n
	}
	return out
}

func (f wordFinder) at(sentence string, tokens []token, i int) (int, []passage.Word) {
	for n := min(maxPhraseWords, len(tokens)-i); n > 1; n-- {
		if phrase, ok := adjoining(sentence, tokens[i:i+n]); ok {
			if w, ok := f.phrase(phrase); ok {
				return n, []passage.Word{w}
			}
		}
	}
	t := tokens[i]
	word := strings.ToLower(t.text)
	if w, ok := f.studied[word]; ok {
		found := []passage.Word{w}
		if exact, first, _ := f.dictionary.exact(word); first && exact.meaning != "" && !strings.EqualFold(w.Text, word) {
			found = append([]passage.Word{exact.asWord()}, found...)
		}
		return 1, found
	}
	if grammarWords[word] || len(word) == 1 {
		return 1, nil
	}
	entries := f.dictionary.lookUp(word)
	if len(entries) == 0 && !t.capital() {
		entries = []dictionaryEntry{{word: word}}
	}
	var out []passage.Word
	for _, e := range entries {
		if w, ok := f.studied[strings.ToLower(e.word)]; ok {
			out = append(out, w)
		} else {
			out = append(out, e.asWord())
		}
	}
	return 1, out
}

func adjoining(sentence string, tokens []token) ([]string, bool) {
	words := make([]string, len(tokens))
	for i, t := range tokens {
		words[i] = strings.ToLower(t.text)
		if i == 0 {
			continue
		}
		if gap := sentence[tokens[i-1].end:t.start]; gap != " " && gap != "-" {
			return nil, false
		}
	}
	return words, true
}

func (f wordFinder) phrase(words []string) (passage.Word, bool) {
	last := len(words) - 1
	for _, first := range append([]string{words[0]}, f.dictionary.baseWords(words[0])...) {
		for _, end := range append([]string{words[last]}, f.dictionary.baseWords(words[last])...) {
			middle := append([]string{first}, words[1:last]...)
			for _, joiner := range []string{" ", "-"} {
				text := strings.Join(append(middle, end), joiner)
				if w, ok := f.studied[text]; ok {
					return w, true
				}
				if e := f.dictionary.entries[text]; e.meaning != "" && !onlyGrammar(words) {
					return e.asWord(), true
				}
			}
		}
	}
	return passage.Word{}, false
}

func onlyGrammar(words []string) bool {
	return !slices.ContainsFunc(words, func(w string) bool { return !grammarWords[w] })
}

func (e dictionaryEntry) asWord() passage.Word {
	return passage.Word{Text: e.word, Reading: e.ipa, Summary: e.meaning, State: passage.WordNew}
}
