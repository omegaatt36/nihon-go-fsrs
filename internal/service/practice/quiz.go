package practice

import (
	"math/rand/v2"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Question is a single multiple-choice prompt. Romaji and Glyph always describe
// the picked kana regardless of direction, so the result view shows the canonical pair.
type Question struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Romaji    string
	Glyph     string
	Prompt    string
	Answer    string
	Options   []string
	// Hiragana is the correct kana's progress ItemKey. Glyph follows the requested Mode, but progress
	// always keys off the hiragana spelling, so both syllabaries share one memory state.
	Hiragana string
	// Audio is the clip for the correct kana; listening questions play it before answering.
	Audio string
}

// Quiz generates four-choice questions from a fixed kana table.
type Quiz struct {
	kanas     []domain.Kana
	kanaAudio map[string]string
}

// CorrectPickFunc selects, from Generate's filtered pool, the index that becomes the
// correct answer (the hook scheduling biases through). Out of range falls back to random.
type CorrectPickFunc func(pool []domain.Kana) (int, error)

// FocusPicker returns a CorrectPickFunc selecting the item whose ItemKey equals
// key, falling back to random when absent. Used by /ui/review's retry links.
func FocusPicker(key string) CorrectPickFunc {
	return func(pool []domain.Kana) (int, error) {
		for i, k := range pool {
			if k.ItemKey() == key {
				return i, nil
			}
		}
		return -1, nil
	}
}

// NewQuiz builds a Quiz over the given kana set and optional hiragana-to-clip
// audio map. The slice order is the teaching order: the scheduler introduces new
// kana from its front. It panics below four kana that hiragana questions can
// ask (loanword sounds are katakana only), since every question needs four choices.
func NewQuiz(kanas []domain.Kana, kanaAudio ...map[string]string) *Quiz {
	if len(filterForMode(kanas, domain.ModeHiragana)) < 4 {
		panic("quiz: need at least four kana with a hiragana spelling to build choices")
	}
	var audio map[string]string
	if len(kanaAudio) > 0 && len(kanaAudio[0]) > 0 {
		audio = make(map[string]string, len(kanaAudio[0]))
		for k, v := range kanaAudio[0] {
			audio[k] = v
		}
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

// Generate returns one randomized question for the requested mode, direction, and set. Invalid values fall back to
// safe defaults, and a sub-four pool widens to SetAll so practice never dead-ends. Optional pick pins the correct answer.
func (q *Quiz) Generate(mode domain.Mode, direction domain.Direction, set domain.KanaSet, pick ...CorrectPickFunc) Question {
	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	question, _, _ := q.generate(mode, direction, set, false, pick...)
	return question
}

// GeneratePlanned requires the picker to select an eligible answer: ok=false when it
// finds none, instead of falling back to a random item the daily plan never admitted.
func (q *Quiz) GeneratePlanned(mode domain.Mode, direction domain.Direction, set domain.KanaSet, pick CorrectPickFunc) (Question, bool, error) {
	return q.generate(mode, direction, set, true, pick)
}

func (q *Quiz) generate(mode domain.Mode, direction domain.Direction, set domain.KanaSet, requirePick bool, pick ...CorrectPickFunc) (Question, bool, error) {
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
		// The learner draws the answer, so there is nothing to choose from.
		options = nil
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
		// The clip is the prompt.
		return "", k.Char(mode)
	default:
		return k.Romaji, k.Char(mode)
	}
}

// filterWordsBySet returns pool entries whose JLPT level belongs to s,
// shared by WordQuiz and VerbQuiz so both drills filter identically.
func filterWordsBySet(pool []domain.Word, s domain.WordSet) []domain.Word {
	out := make([]domain.Word, 0, len(pool))
	for _, w := range pool {
		if s.Matches(w.Level) {
			out = append(out, w)
		}
	}
	return out
}

// filterBySet returns the kana whose Kind belongs to the practice set.
func (q *Quiz) filterBySet(set domain.KanaSet) []domain.Kana {
	out := make([]domain.Kana, 0, len(q.kanas))
	for _, k := range q.kanas {
		if set.Matches(k.Kind) {
			out = append(out, k)
		}
	}
	return out
}

// eligible returns the kana a question in mode may ask or offer: the set's pool,
// widened to the whole table below four entries. NewQuiz guarantees the widened
// pool holds four, so choices never need a kana the mode cannot ask.
func (q *Quiz) eligible(mode domain.Mode, set domain.KanaSet) []domain.Kana {
	pool := filterForMode(q.filterBySet(set), mode)
	if len(pool) < 4 {
		pool = filterForMode(q.kanas, mode)
	}
	return pool
}

// filterForMode drops loanword sounds from hiragana questions: they exist only in
// katakana, so as options they give the answer away.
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

// PoolKeys returns the ItemKeys of the set's curriculum: every sound in it across
// both syllabaries, which progress bars count against. It is not the pool one mode
// can ask; hiragana questions skip loanword sounds (see eligible).
func (q *Quiz) PoolKeys(set domain.KanaSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, k := range pool {
		keys[i] = k.ItemKey()
	}
	return keys
}

// pickDistinctOptions returns four pool indices whose rendered options are pairwise distinct, correct
// answer first (pinned to forced when valid). Duplicate renders like づ/ず ("zu") force re-rolls, then a pickN fallback.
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

// confusableIndices returns shuffled pool indices whose Romaji is shape-confusable with the correct
// answer's (domain.ConfusableRomaji). pickNBiased consumes this single tier front-to-back.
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

// maxSimilarDistractors caps how many of the three distractors come from the similar
// pool, so at least one distractor is always plain random and not equally plausible.
const maxSimilarDistractors = 2

// resolveCorrect returns forced when it names a valid index in [0,n), else a uniform random index.
// It is pulled out so callers know the correct answer before choosing distractors.
func resolveCorrect(n, forced int) int {
	if forced >= 0 && forced < n {
		return forced
	}
	return rand.IntN(n)
}

// pickNBiased returns k distinct indices in [0,n), correct answer first. Up to maxSimilar slots fill from the
// front of similar. The rest top up randomly, with a relax-to-fit fallback for tiny pools.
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
		// Never-dead-end fallback: relax the strict exclusion so a small or
		// heavily-overlapping pool still reaches k.
		used = make(map[int]struct{}, k)
		for _, idx := range out {
			used[idx] = struct{}{}
		}
		out = append(out, randomFill(n, k-len(out), used)...)
	}
	return out
}

// randomFill returns up to need shuffled indices in [0,n) not present in
// excluded. It can return fewer than need, and callers handle a short result.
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

// pickN returns k distinct indices in [0,n) in random order, pinning forced as the
// correct answer when valid. The pure-random fallback the biased pickers retry into.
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
