package practice

import (
	"maps"
	"math/rand/v2"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type Question struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Romaji    string
	Glyph     string
	Prompt    string
	Answer    string
	Options   []string
	Hiragana  string
	Audio     string
}

type Quiz struct {
	kanas     []domain.Kana
	kanaAudio map[string]string
}

func NewQuiz(kanas []domain.Kana, kanaAudio ...map[string]string) *Quiz {
	if len(filterForMode(kanas, domain.ModeHiragana)) < 4 {
		panic("quiz: need at least four kana with a hiragana spelling to build choices")
	}
	var audio map[string]string
	if len(kanaAudio) > 0 && len(kanaAudio[0]) > 0 {
		audio = make(map[string]string, len(kanaAudio[0]))
		maps.Copy(audio, kanaAudio[0])
	}
	return &Quiz{kanas: kanas, kanaAudio: audio}
}

func (q *Quiz) kanaAudioFile(hiragana string) string {
	if q == nil || len(q.kanaAudio) == 0 {
		return ""
	}
	name := q.kanaAudio[hiragana]
	if name == "" || strings.Contains(name, "/") {
		return name
	}
	return "kana/" + name
}

func (q *Quiz) Generate(mode domain.Mode, direction domain.Direction, set domain.KanaSet, pick ...PickFunc[domain.Kana]) Question {
	question, _, _ := q.generate(mode, direction, set, false, pick...)
	return question
}

func (q *Quiz) GeneratePlanned(mode domain.Mode, direction domain.Direction, set domain.KanaSet, pick PickFunc[domain.Kana]) (Question, bool, error) {
	return q.generate(mode, direction, set, true, pick)
}

func (q *Quiz) generate(mode domain.Mode, direction domain.Direction, set domain.KanaSet, requirePick bool, pick ...PickFunc[domain.Kana]) (Question, bool, error) {
	if !mode.Valid() {
		mode = domain.ModeHiragana
	}
	if !direction.Valid() {
		direction = domain.DirectionForward
	}
	if !set.Valid() {
		set = domain.SetAll
	}

	mode = set.PracticeMode(mode)
	pool := q.eligible(mode, set)

	forced := -1
	if len(pick) > 0 && pick[0] != nil {
		var err error
		if forced, err = pick[0](pool); err != nil {
			return Question{}, false, err
		}
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return Question{}, false, nil
	}

	picked := pickDistinctOptions(pool, direction, mode, forced)
	var correct domain.Kana
	for i, idx := range picked {
		if i == 0 {
			correct = pool[idx]
		}
	}

	var options []string
	for _, idx := range picked {
		k := pool[idx]
		switch direction {
		case domain.DirectionReverse:
			options = append(options, k.Romaji)
		default:
			options = append(options, k.Char(mode))
		}
	}
	shuffleStrings(options)
	if direction == domain.DirectionWriting {
		options = options[:0]
	}

	var romaji, glyph string
	romaji = correct.Romaji
	glyph = correct.Char(mode)

	prompt, answer := kanaPromptAnswer(correct, mode, direction)

	return Question{
		Mode:      mode,
		Direction: direction,
		Set:       set,
		Romaji:    romaji,
		Glyph:     glyph,
		Prompt:    prompt,
		Answer:    answer,
		Options:   options,
		Hiragana:  correct.ItemKey(),
		Audio:     q.kanaAudioFile(correct.ItemKey()),
	}, true, nil
}

func kanaPromptAnswer(k domain.Kana, mode domain.Mode, direction domain.Direction) (string, string) {
	switch direction {
	case domain.DirectionReverse:
		return k.Char(mode), k.Romaji
	case domain.DirectionListening:
		return "", k.Char(mode)
	default:
		return k.Romaji, k.Char(mode)
	}
}

func filterWordsBySet(pool []domain.Word, s domain.WordSet) []domain.Word {
	out := make([]domain.Word, 0, len(pool))
	for _, w := range pool {
		if s.Matches(w.Level) {
			out = append(out, w)
		}
	}
	return out
}

func (q *Quiz) filterBySet(set domain.KanaSet) []domain.Kana {
	out := make([]domain.Kana, 0, len(q.kanas))
	for _, k := range q.kanas {
		if set.Matches(k.Kind) {
			out = append(out, k)
		}
	}
	return out
}

func (q *Quiz) eligible(mode domain.Mode, set domain.KanaSet) []domain.Kana {
	pool := filterForMode(q.filterBySet(set), mode)
	if len(pool) < 4 {
		pool = filterForMode(q.kanas, mode)
	}
	return pool
}

func filterForMode(pool []domain.Kana, mode domain.Mode) []domain.Kana {
	if mode == domain.ModeKatakana {
		return pool
	}
	out := make([]domain.Kana, 0, len(pool))
	for _, k := range pool {
		if k.Kind != domain.KindGaikoku {
			out = append(out, k)
		}
	}
	return out
}

func (q *Quiz) PoolKeys(set domain.KanaSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, k := range pool {
		keys[i] = k.ItemKey()
	}
	return keys
}

func pickDistinctOptions(pool []domain.Kana, direction domain.Direction, mode domain.Mode, forced int) []int {
	const k = 4
	for range 8 {
		correct := resolveCorrect(len(pool), forced)
		similar := confusableIndices(pool, mode, correct)
		idxs := pickNBiased(len(pool), k, correct, similar, maxSimilarDistractors)
		seen := make(map[string]struct{}, k)
		ok := true
		for _, idx := range idxs {
			text := optionText(pool[idx], direction, mode)
			if _, dup := seen[text]; dup {
				ok = false
				break
			}
			seen[text] = struct{}{}
		}
		if ok {
			return idxs
		}
	}
	return pickN(len(pool), k, forced)
}

func confusableIndices(pool []domain.Kana, mode domain.Mode, correctIdx int) []int {
	confusable := domain.ConfusableRomaji(mode, pool[correctIdx].Romaji)
	if len(confusable) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(confusable))
	for _, r := range confusable {
		set[r] = struct{}{}
	}

	var out []int
	for i, k := range pool {
		if i == correctIdx {
			continue
		}
		if _, ok := set[k.Romaji]; ok {
			out = append(out, i)
		}
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func optionText(k domain.Kana, direction domain.Direction, mode domain.Mode) string {
	if direction == domain.DirectionReverse {
		return k.Romaji
	}
	return k.Char(mode)
}

const maxSimilarDistractors = 2

func resolveCorrect(n, forced int) int {
	if forced >= 0 && forced < n {
		return forced
	}
	return rand.IntN(n)
}

func pickNBiased(n, k, correct int, similar []int, maxSimilar int) []int {
	used := make(map[int]struct{}, k)
	used[correct] = struct{}{}
	out := make([]int, 1, k)
	out[0] = correct

	excluded := make(map[int]struct{}, len(similar)+1)
	excluded[correct] = struct{}{}

	budget := min(k, 1+maxSimilar)
	for _, idx := range similar {
		excluded[idx] = struct{}{}
		if len(out) >= budget {
			continue
		}
		if _, dup := used[idx]; dup {
			continue
		}
		out = append(out, idx)
		used[idx] = struct{}{}
	}

	if len(out) < k {
		out = append(out, randomFill(n, k-len(out), excluded)...)
	}
	if len(out) < k {
		used = make(map[int]struct{}, k)
		for _, idx := range out {
			used[idx] = struct{}{}
		}
		out = append(out, randomFill(n, k-len(out), used)...)
	}
	return out
}

func randomFill(n, need int, excluded map[int]struct{}) []int {
	rest := make([]int, 0, n-len(excluded))
	for i := range n {
		if _, ok := excluded[i]; !ok {
			rest = append(rest, i)
		}
	}
	rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	if need > len(rest) {
		need = len(rest)
	}
	return rest[:need]
}

func pickN(n, k, forced int) []int {
	if forced < 0 || forced >= n {
		idxs := make([]int, n)
		for i := range idxs {
			idxs[i] = i
		}
		rand.Shuffle(n, func(i, j int) { idxs[i], idxs[j] = idxs[j], idxs[i] })
		return idxs[:k]
	}

	rest := make([]int, 0, n-1)
	for i := range n {
		if i != forced {
			rest = append(rest, i)
		}
	}
	rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	out := make([]int, 0, k)
	out = append(out, forced)
	out = append(out, rest[:k-1]...)
	return out
}

func shuffleStrings(s []string) {
	rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}
