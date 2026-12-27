package jpcourse

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// Word-order sentences are cut into this many chunks at least and at most;
// shorter ones are no puzzle and longer ones are a chore on a phone.
const (
	OrderMinChunks = 3
	OrderMaxChunks = 7
)

// CourseOrder is one textbook sentence cut into the chunks the learner arranges.
type CourseOrder struct {
	course.Sentence
	Chunks []string
}

// ItemKey returns the sentence's progress key.
func (o CourseOrder) ItemKey() string {
	return o.Target
}

// orderParticles are the particles that close a chunk when they follow a
// word. Longer ones come first so から wins over か.
var orderParticles = []string{"から", "まで", "より", "では", "には", "へは", "とは", "でも", "など", "だけ", "は", "が", "を", "に", "で", "へ", "と", "も", "の", "や"}

// orderCopulas follow a word without closing its chunk, though some start
// with a particle's kana.
var orderCopulas = []string{"ではありません", "じゃありません", "でしょう", "でした", "です", "じゃ"}

// orderKanaWords are common kana-only words of beginner sentences. A word in
// a kana run must be known to cut the particle after it off from it.
var orderKanaWords = []string{
	"これ", "それ", "あれ", "どれ", "ここ", "そこ", "あそこ", "どこ", "こちら", "そちら", "あちら", "どちら",
	"この", "その", "あの", "どの", "わたし", "あなた", "だれ", "なに", "なん", "いつ", "いくら", "いくつ",
	"どう", "どうして", "どうぞ", "どのくらい", "ちょっと", "とても", "あまり", "よく", "いつも", "まだ", "もう",
	"そして", "それから", "でも", "みんな", "ぜんぶ", "いっしょに", "たくさん", "すこし", "ときどき", "ずっと", "はい", "いいえ",
	"たまご", "たばこ", "はし", "はさみ", "みかん", "りんご", "かばん", "にんじん", "きれい", "いろいろ",
}

// orderSuffixes follow a name in its chunk: 王さんは.
var orderSuffixes = []string{"さん", "ちゃん", "くん", "さま", "たち"}

// orderPrenominals point at the noun after them and stay in its chunk.
var orderPrenominals = map[string]bool{"この": true, "その": true, "あの": true, "どの": true, "どんな": true}

// orderLoneWords stand alone before the rest of the sentence: 昨日 公園で, not 昨日公園で.
var orderLoneWords = map[string]bool{
	"今": true, "今日": true, "昨日": true, "明日": true, "今朝": true, "今晩": true, "ゆうべ": true, "毎日": true, "毎朝": true, "毎晩": true,
	"先週": true, "今週": true, "来週": true, "先月": true, "今月": true, "来月": true, "去年": true, "今年": true, "来年": true, "一番": true,
}

// orderChainParticles may follow another particle in one chunk: 台北へも, 日本では.
var orderChainParticles = []string{"は", "も", "の"}

// orderChainHeads are the particles another particle may follow.
var orderChainHeads = []string{"から", "まで", "より", "に", "で", "へ", "と"}

// orderFinals end a sentence and stay with its last chunk.
var orderFinals = []string{"よね", "かね", "か", "よ", "ね"}

// orderCounters close a number: 2つ 食べます, 1時間 勉強しました.
var orderCounters = []string{"週間", "時間", "か月", "ヶ月", "時半", "つ", "月", "時", "分", "回", "台", "枚", "人", "冊", "本", "匹", "杯", "階", "日", "年", "歳", "円", "個", "度"}

// orderNumberTails may follow a counter: 3時間ぐらい.
var orderNumberTails = []string{"ぐらい", "くらい", "ごろ"}

// chainParticle returns the particle at the start of s that may follow the
// particle that chunk ends with, such as へも or などが.
func chainParticle(chunk, s string) string {
	if strings.HasSuffix(chunk, "など") || strings.HasSuffix(chunk, "だけ") {
		return prefixIn(s, []string{"は", "も", "が", "を", "に", "で"})
	}
	for _, p := range orderChainHeads {
		if strings.HasSuffix(chunk, p) {
			return prefixIn(s, orderChainParticles)
		}
	}
	return ""
}

// CourseOrderWords returns the course's own words of more than one character,
// which the chunker recognizes beside its built-in ones.
func CourseOrderWords(c course.Course) map[string]bool {
	words := map[string]bool{}
	for _, l := range c.Lessons {
		for _, e := range l.Entries {
			if w := strings.TrimSpace(e.Word); utf8.RuneCountInString(w) > 1 {
				words[w] = true
			}
		}
	}
	return words
}

// FileOrderWords returns the words of more than one character across parsed
// or edited file lessons, for chunking before a course is matched against a
// vocabulary catalog.
func FileOrderWords(lessons []course.FileLesson) map[string]bool {
	words := map[string]bool{}
	for _, l := range lessons {
		for _, w := range l.Words {
			if s := strings.TrimSpace(w.Target); utf8.RuneCountInString(s) > 1 {
				words[s] = true
			}
		}
	}
	return words
}

// InspectOrderChunks cuts a one-sentence example into the chunks the learner
// arranges and explains why a sentence is rejected. When the chunk count falls
// outside [OrderMinChunks, OrderMaxChunks], the produced chunks are still
// returned alongside ok=false for diagnostics and UI previews.
func InspectOrderChunks(ja string, words map[string]bool) (chunks []string, ok bool, reason string) {
	ja = strings.TrimSpace(ja)
	body := strings.TrimRight(ja, "。？！?!")
	if body == "" {
		return nil, false, "empty body"
	}
	if strings.ContainsAny(body, "。？！?!（）()「」『』… \n") {
		return nil, false, "contains disallowed punctuation, brackets, quotes, ellipsis, space, or newline"
	}
	dict := map[string]bool{}
	for _, w := range orderKanaWords {
		dict[w] = true
	}
	for w := range orderLoneWords {
		dict[w] = true
	}
	for w := range words {
		dict[w] = true
	}

	const (
		start    = iota // nothing in the chunk yet
		kanji           // inside kanji, katakana or digits: more of them join a compound
		word            // just after a known word
		tail            // inside kana that is not a known word, such as a verb ending
		particle        // after a particle: the next word starts a chunk
		closed          // after a lone word or a counted number: the next word starts a chunk
		prefix          // after お or ご before a kanji word
	)
	var cur strings.Builder
	state, last, number := start, "", false
	flush := func() {
		if cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		state, last, number = start, "", false
	}
	for i := 0; i < len(body); {
		rest := body[i:]
		r, size := utf8.DecodeRuneInString(rest)
		if r == '、' || r == ',' {
			cur.WriteString(rest[:size])
			flush()
			i += size
			continue
		}
		if r == 'ー' {
			cur.WriteString(rest[:size])
			i += size
			continue
		}
		if state != start && prefixIn(rest, orderFinals) == rest {
			cur.WriteString(rest)
			break
		}
		if state == kanji || state == word {
			if p := prefixIn(rest, orderSuffixes); p != "" {
				cur.WriteString(p)
				i += len(p)
				state, last = word, ""
				continue
			}
		}
		if state == word && IsKanaWord(last) && strings.HasPrefix(rest, "な") {
			// A na-adjective keeps its な: きれいな 国です.
			cur.WriteString("な")
			i += len("な")
			state, last = tail, ""
			continue
		}
		afterWord := (state == kanji || state == word || state == closed) && !orderPrenominals[last]
		if afterWord || state == particle {
			if p := prefixIn(rest, orderCopulas); p != "" {
				cur.WriteString(p)
				i += len(p)
				state, last = tail, ""
				continue
			}
		}
		if afterWord {
			if p := orderParticle(rest); p != "" {
				cur.WriteString(p)
				i += len(p)
				state = particle
				continue
			}
		}
		// A word starts a chunk unless it extends the one before it.
		fresh := state == particle || state == closed || state == tail ||
			(state == word && !orderPrenominals[last] && (IsKanaWord(last) || orderLoneWords[last]))
		if state == closed && number && (unicode.IsDigit(r) || r == '半') {
			fresh = false
		}
		if unicode.IsDigit(r) || (r == '何' && prefixIn(rest[size:], orderCounters) != "") {
			if fresh {
				flush()
			}
			n := numberLen(rest)
			cur.WriteString(rest[:n])
			i += n
			state, last, number = closed, "", true
			continue
		}
		if state != prefix && (state != tail || !unicode.Is(unicode.Hiragana, r)) {
			if w := longestWord(rest, dict); w != "" {
				if fresh {
					flush()
				}
				cur.WriteString(w)
				i += len(w)
				state, last = word, w
				if orderLoneWords[w] {
					state = closed
				}
				continue
			}
		}
		if state == particle {
			if p := chainParticle(cur.String(), rest); p != "" {
				cur.WriteString(p)
				i += len(p)
				continue
			}
		}
		if unicode.Is(unicode.Hiragana, r) {
			if (r == 'お' || r == 'ご') && (state == start || state == particle || state == closed) && i+size < len(body) {
				if n, _ := utf8.DecodeRuneInString(body[i+size:]); !unicode.Is(unicode.Hiragana, n) {
					if state != start {
						flush()
					}
					cur.WriteString(rest[:size])
					i += size
					state = prefix
					continue
				}
			}
			if state == particle || state == closed || (state == word && IsKanaWord(last) && !orderPrenominals[last]) {
				flush()
			}
			cur.WriteString(rest[:size])
			i += size
			state, last = tail, ""
			continue
		}
		if fresh {
			flush()
		}
		cur.WriteString(rest[:size])
		i += size
		state, last = kanji, ""
	}
	flush()
	if len(chunks) > 0 {
		chunks[len(chunks)-1] += ja[len(body):]
	}
	if len(chunks) < OrderMinChunks || len(chunks) > OrderMaxChunks {
		return chunks, false, fmt.Sprintf("chunk count %d outside [%d,%d]", len(chunks), OrderMinChunks, OrderMaxChunks)
	}
	return chunks, true, ""
}

// OrderChunks cuts a one-sentence example into the chunks the learner
// arranges: each word with the particles after it, a comma ending its chunk,
// and a verb or adjective kept whole with its endings. words adds the course's
// own words to the built-in ones. It reports false for a sentence it should
// not cut: more than one sentence, brackets or quotes, or too few or many chunks.
func OrderChunks(ja string, words map[string]bool) ([]string, bool) {
	chunks, ok, _ := InspectOrderChunks(ja, words)
	if !ok {
		return nil, false
	}
	return chunks, true
}

// orderParticle returns the particle that s starts with, if any. や joins a
// word such as 賑やか unless a new word follows it.
func orderParticle(s string) string {
	p := prefixIn(s, orderParticles)
	if p == "や" {
		if n, _ := utf8.DecodeRuneInString(s[len(p):]); unicode.Is(unicode.Hiragana, n) {
			return ""
		}
	}
	return p
}

// numberLen measures a number with its counter and any ぐらい after it.
func numberLen(s string) int {
	n := 0
	if strings.HasPrefix(s, "何") {
		n = len("何")
	}
	for n < len(s) {
		r, size := utf8.DecodeRuneInString(s[n:])
		if !unicode.IsDigit(r) {
			break
		}
		n += size
	}
	if c := prefixIn(s[n:], orderCounters); c != "" {
		n += len(c)
		if t := prefixIn(s[n:], orderNumberTails); t != "" {
			n += len(t)
		}
	}
	return n
}

func prefixIn(s string, list []string) string {
	for _, p := range list {
		if strings.HasPrefix(s, p) {
			return p
		}
	}
	return ""
}

func longestWord(s string, words map[string]bool) string {
	best := ""
	for w := range words {
		if len(w) > len(best) && strings.HasPrefix(s, w) {
			best = w
		}
	}
	return best
}

// CourseOrders returns the course's sentences that cut cleanly into chunks, for
// every lesson up to through, or that lesson alone when only is set.
// extraWords supplies additional known kana nouns (such as Catalog.OrderKanaWords).
func CourseOrders(c course.Course, through int, only bool, extraWords ...map[string]bool) []CourseOrder {
	words := CourseOrderWords(c)
	for _, m := range extraWords {
		for w := range m {
			words[w] = true
		}
	}
	var out []CourseOrder
	for _, s := range c.Sentences(through, only) {
		if chunks, ok := OrderChunks(s.Target, words); ok {
			out = append(out, CourseOrder{Sentence: s, Chunks: chunks})
		}
	}
	return out
}
