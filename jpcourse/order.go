package jpcourse

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const (
	OrderMinChunks = 3
	OrderMaxChunks = 7
)

type CourseOrder struct {
	course.Sentence
	Chunks []string
}

func (o CourseOrder) ItemKey() string {
	return o.Target
}

var orderParticles = []string{"から", "まで", "より", "では", "には", "へは", "とは", "でも", "など", "だけ", "は", "が", "を", "に", "で", "へ", "と", "も", "の", "や"}

var orderCopulas = []string{"ではありません", "じゃありません", "でしょう", "でした", "です", "じゃ"}

var orderKanaWords = wordSet(
	"これ", "それ", "あれ", "どれ", "ここ", "そこ", "あそこ", "どこ", "こちら", "そちら", "あちら", "どちら",
	"この", "その", "あの", "どの", "わたし", "あなた", "だれ", "なに", "なん", "いつ", "いくら", "いくつ",
	"どう", "どうして", "どうぞ", "どのくらい", "ちょっと", "とても", "あまり", "よく", "いつも", "まだ", "もう",
	"そして", "それから", "でも", "みんな", "ぜんぶ", "いっしょに", "たくさん", "すこし", "ときどき", "ずっと", "はい", "いいえ",
	"たまご", "たばこ", "はし", "はさみ", "みかん", "りんご", "かばん", "にんじん", "きれい", "いろいろ",
)

var orderSuffixes = []string{"さん", "ちゃん", "くん", "さま", "たち"}

var orderPrenominals = map[string]bool{"この": true, "その": true, "あの": true, "どの": true, "どんな": true}

var orderLoneWords = map[string]bool{
	"今": true, "今日": true, "昨日": true, "明日": true, "今朝": true, "今晩": true, "ゆうべ": true, "毎日": true, "毎朝": true, "毎晩": true,
	"先週": true, "今週": true, "来週": true, "先月": true, "今月": true, "来月": true, "去年": true, "今年": true, "来年": true, "一番": true,
}

var orderChainParticles = []string{"は", "も", "の"}

var orderChainHeads = []string{"から", "まで", "より", "に", "で", "へ", "と"}

var orderFinals = []string{"よね", "かね", "か", "よ", "ね"}

var orderCounters = []string{"週間", "時間", "か月", "ヶ月", "時半", "つ", "月", "時", "分", "回", "台", "枚", "人", "冊", "本", "匹", "杯", "階", "日", "年", "歳", "円", "個", "度"}

var orderNumberTails = []string{"ぐらい", "くらい", "ごろ"}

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

func InspectOrderChunks(ja string, words map[string]bool) (chunks []string, ok bool, reason string) {
	ja = strings.TrimSpace(ja)
	body := strings.TrimRight(ja, "。？！?!")
	if body == "" {
		return nil, false, "empty body"
	}
	if strings.ContainsAny(body, "。？！?!（）()「」『』… \n") {
		return nil, false, "contains disallowed punctuation, brackets, quotes, ellipsis, space, or newline"
	}

	const (
		start = iota
		kanji
		word
		tail
		particle
		closed
		prefix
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
			if w := longestWord(rest, orderKanaWords, orderLoneWords, words); w != "" {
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

// OrderChunks cuts a sentence into the pieces a learner puts in order, each word with
// the particles after it. words adds to the built-in ones. It reports false for more
// than one sentence, for brackets or quotes, and for too few or too many pieces.
func OrderChunks(ja string, words map[string]bool) ([]string, bool) {
	chunks, ok, _ := InspectOrderChunks(ja, words)
	if !ok {
		return nil, false
	}
	return chunks, true
}

func orderParticle(s string) string {
	p := prefixIn(s, orderParticles)
	if p == "や" {
		if n, _ := utf8.DecodeRuneInString(s[len(p):]); unicode.Is(unicode.Hiragana, n) {
			return ""
		}
	}
	return p
}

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

func longestWord(s string, dicts ...map[string]bool) string {
	best := ""
	for end := range len(s) + 1 {
		if end < len(s) && !utf8.RuneStart(s[end]) {
			continue
		}
		for _, dict := range dicts {
			if _, ok := dict[s[:end]]; ok {
				best = s[:end]
				break
			}
		}
	}
	return best
}

func wordSet(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}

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
