package practice

import (
	"math/rand/v2"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// WordQuestion is a single vocabulary multiple-choice prompt. Word carries the full record so the result
// view can show the kanji/kana/romaji/audio/example tuple.
type WordQuestion struct {
	Direction domain.WordDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	Options   []string
	Word      domain.Word
	// Accepted lists every text a typed answer scores correct against: Answer, plus for WordMeaningReading
	// the word's Alts.
	Accepted []string
	// Affixes splits a WordKanjiReading prompt into visible kana and the
	// hidden kanji run (see domain.SplitAffixes). Zero for other directions.
	Affixes domain.KanaAffixes
	// StemOnly marks the degraded question that asks only for
	// Affixes.Stem's reading. See generateKanjiReading.
	StemOnly bool
}

// WordQuiz generates four-choice vocabulary questions from a fixed word table.
type WordQuiz struct {
	words []domain.Word
	// english shows meanings in English where a word has an English gloss (domain.Word.Gloss).
	english bool
}

// WordPickFunc selects, from Generate's filtered pool, the index that becomes
// the correct answer (see Scheduler.WordPicker). Out of range falls back to random.
type WordPickFunc func(pool []domain.Word) (int, error)

// WordFilter narrows a vocab pool before question assembly. GenerateFiltered
// applies it after the set/direction filters; Scheduler.VocabFilter builds the
// known-mark exclusion filter from the user's marks.
type WordFilter func(pool []domain.Word) []domain.Word

// FocusWordPicker returns a WordPickFunc selecting the item whose ItemKey equals
// key, falling back to random when absent. Used by /ui/review's retry links.
func FocusWordPicker(key string) WordPickFunc {
	return func(pool []domain.Word) (int, error) {
		for i, w := range pool {
			if w.ItemKey() == key {
				return i, nil
			}
		}
		return -1, nil
	}
}

// NewWordQuiz builds a WordQuiz over the given word set. It panics below four
// entries, since distractor selection needs four.
func NewWordQuiz(words []domain.Word) *WordQuiz {
	if len(words) < 4 {
		panic("wordquiz: need at least four words to build choices")
	}
	return &WordQuiz{words: words}
}

// With returns a quiz over q's words followed by extra, such as one learner's
// own textbook words, or q itself when extra is empty.
func (q *WordQuiz) With(extra []domain.Word) *WordQuiz {
	if len(extra) == 0 {
		return q
	}
	return &WordQuiz{words: slices.Concat(q.words, extra), english: q.english}
}

// InEnglish returns a quiz over q's words whose meaning prompts and options are
// English where a word has an English gloss, or q itself when english is false.
func (q *WordQuiz) InEnglish(english bool) *WordQuiz {
	if !english || q.english {
		return q
	}
	return &WordQuiz{words: q.words, english: true}
}

// Generate returns one randomized vocabulary question for the requested direction and set, falling back to
// safe defaults on invalid values. Kanji-reading routes through generateKanjiReading. Listening filters to HasAudio.
func (q *WordQuiz) Generate(direction domain.WordDirection, set domain.WordSet, pick ...WordPickFunc) WordQuestion {
	if !direction.Valid() {
		direction = domain.WordKanjiReading
	}
	if !set.Valid() {
		set = domain.SetAllWords
	}

	pool := q.directionPool(q.filterBySet(set), direction)
	if len(pool) < 4 {
		pool = q.words
	}

	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	forced, _ := resolveForced(pool, pick)
	return q.question(pool, set, direction, forced)
}

// directionPool keeps the words direction can ask: a reading question needs
// kanji to read, a listening question needs a clip, and picking the written
// word by ear needs both.
func (q *WordQuiz) directionPool(pool []domain.Word, direction domain.WordDirection) []domain.Word {
	if direction == domain.WordKanjiReading || direction == domain.WordListeningWord {
		pool = filterHasKanji(pool)
	}
	if direction.Listening() {
		pool = filterHasAudio(pool)
	}
	return pool
}

// GenerateFiltered is Generate with a caller-supplied WordFilter applied at
// pool-build time (known-mark exclusion) and no widening fallback: when the
// filtered pool holds fewer than four words it reports ok=false — "nothing to
// select" — instead of resurrecting filtered-out words from the full table.
func (q *WordQuiz) GenerateFiltered(direction domain.WordDirection, set domain.WordSet, filter WordFilter, pick ...WordPickFunc) (WordQuestion, bool) {
	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	question, ok, _ := q.generateFiltered(direction, set, filter, false, pick...)
	return question, ok
}

// GenerateByShape asks a word the way its written shape calls for: a word
// with kanji asks its reading, and a kana-only word asks its meaning. A false
// friend, whose kanji mislead a Chinese reader, is asked both. pickFor
// returns the picker for a direction. Each word is only ever picked in the
// direction of its shape, so the mode adds no second card per word and no
// second new-item slot. Which shape goes first is drawn by the shapes' share
// of the pool; the other shape is tried when the first has nothing eligible.
// Distractors widen to the whole table when the pool is short, so a small
// textbook lesson still gets four options.
func (q *WordQuiz) GenerateByShape(set domain.WordSet, filter WordFilter, pickFor func(domain.WordDirection) WordPickFunc) (WordQuestion, bool, error) {
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := q.filterBySet(set)
	if filter != nil {
		pool = filter(pool)
	}
	kanji := filterHasKanji(pool)
	meaning := slices.DeleteFunc(slices.Clone(pool), func(w domain.Word) bool { return w.HasKanji() && !w.IsFalseFriend() })
	type shape struct {
		direction domain.WordDirection
		words     []domain.Word
		// distractors widen the question pool after the shape's own words.
		distractors [][]domain.Word
	}
	shapes := []shape{
		{domain.WordKanjiReading, kanji, [][]domain.Word{filterHasKanji(q.words)}},
		{domain.WordReadingMeaning, meaning, [][]domain.Word{pool, q.words}},
	}
	if total := len(kanji) + len(meaning); total > 0 && rand.IntN(total) < len(meaning) {
		shapes[0], shapes[1] = shapes[1], shapes[0]
	}
	for _, sh := range shapes {
		if len(sh.words) == 0 {
			continue
		}
		i, err := pickFor(sh.direction)(sh.words)
		if err != nil {
			return WordQuestion{}, false, err
		}
		if i < 0 || i >= len(sh.words) {
			continue
		}
		questionPool := widenPool(sh.words, sh.distractors...)
		if len(questionPool) < optionCount {
			continue
		}
		// The shape's words lead questionPool, so i still indexes the pick.
		return q.question(questionPool, set, sh.direction, i), true, nil
	}
	return WordQuestion{}, false, nil
}

// widenPool returns words followed by the words of more that it lacks. It
// stops widening once the pool holds a few sets of options, so a large pool
// keeps its own distractors.
func widenPool(words []domain.Word, more ...[]domain.Word) []domain.Word {
	out := slices.Clone(words)
	seen := make(map[string]bool, len(words))
	for _, w := range words {
		seen[w.ItemKey()] = true
	}
	for _, source := range more {
		if len(out) >= optionCount*4 {
			break
		}
		for _, w := range source {
			if !seen[w.ItemKey()] {
				seen[w.ItemKey()] = true
				out = append(out, w)
			}
		}
	}
	return out
}

// GeneratePlanned requires the picker to select an eligible answer.
func (q *WordQuiz) GeneratePlanned(direction domain.WordDirection, set domain.WordSet, filter WordFilter, pick WordPickFunc) (WordQuestion, bool, error) {
	return q.generateFiltered(direction, set, filter, true, pick)
}

func (q *WordQuiz) generateFiltered(direction domain.WordDirection, set domain.WordSet, filter WordFilter, requirePick bool, pick ...WordPickFunc) (WordQuestion, bool, error) {
	if !direction.Valid() {
		direction = domain.WordKanjiReading
	}
	if !set.Valid() {
		set = domain.SetAllWords
	}

	pool := q.directionPool(q.filterBySet(set), direction)
	if filter != nil {
		pool = filter(pool)
	}
	if len(pool) < 4 {
		return WordQuestion{}, false, nil
	}

	forced, err := resolveForced(pool, pick)
	if err != nil {
		return WordQuestion{}, false, err
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return WordQuestion{}, false, nil
	}
	return q.question(pool, set, direction, forced), true, nil
}

// resolveForced applies the optional pick func to pool, mirroring Generate's
// forced-index resolution.
func resolveForced(pool []domain.Word, pick []WordPickFunc) (int, error) {
	if len(pick) > 0 && pick[0] != nil {
		return pick[0](pool)
	}
	return -1, nil
}

// question assembles the WordQuestion from a ready pool: the kanji-reading
// special path first, then the generic four-choice build. pool must hold at
// least four words.
func (q *WordQuiz) question(pool []domain.Word, set domain.WordSet, direction domain.WordDirection, forced int) WordQuestion {
	if direction == domain.WordKanjiReading {
		if question, ok := q.generateKanjiReading(pool, set, forced); ok {
			return question
		}
	}

	if direction == domain.WordListeningWord {
		pool, forced = q.withoutHomophones(pool, forced)
	}
	picked := q.pickDistinctWordOptions(pool, direction, forced)
	correct := pool[picked[0]]

	options := make([]string, 0, len(picked))
	for _, idx := range picked {
		options = append(options, q.optionText(pool[idx], direction))
	}
	shuffleStrings(options)

	prompt, answer := q.promptAnswer(correct, direction)
	accepted := wordAccepted(correct, direction, answer)

	return WordQuestion{
		Direction: direction,
		Set:       set,
		Prompt:    prompt,
		Answer:    answer,
		Options:   options,
		Word:      correct,
		Accepted:  accepted,
	}
}

// withoutHomophones keeps the picked word first and drops the words that
// sound the same (橋 and 箸 are both はし), because a listener cannot tell
// them apart. When too few are left, other kanji words from the whole table
// fill the pool. The returned index is the picked word's.
func (q *WordQuiz) withoutHomophones(pool []domain.Word, forced int) ([]domain.Word, int) {
	correct := pool[resolveCorrect(len(pool), forced)]
	soundsDifferent := func(words []domain.Word) []domain.Word {
		return slices.DeleteFunc(slices.Clone(words), func(w domain.Word) bool { return w.Kana == correct.Kana })
	}
	out := widenPool([]domain.Word{correct}, soundsDifferent(pool))
	if len(out) < optionCount {
		out = widenPool(out, soundsDifferent(filterHasKanji(q.words)))
	}
	return out, 0
}

// filterBySet returns the words whose JLPT level belongs to s, delegating to
// the shared filterWordsBySet (also used by VerbQuiz).
func (q *WordQuiz) filterBySet(s domain.WordSet) []domain.Word {
	return filterWordsBySet(q.words, s)
}

// PoolKeys returns the ItemKeys of the set-filtered pool, for scoping progress
// bars to the current practice set without reimplementing the filtering rule.
func (q *WordQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, w := range pool {
		keys[i] = w.ItemKey()
	}
	return keys
}

const (
	optionCount     = 4
	distractorCount = optionCount - 1
)

// generateKanjiReading closes the leak where visible prompt kana gives the answer away (晴れる shows れる):
// options share the visible kana, or the question narrows to the stem reading (StemOnly). ok=false uses the generic path.
func (q *WordQuiz) generateKanjiReading(pool []domain.Word, set domain.WordSet, forced int) (WordQuestion, bool) {
	correct := pool[resolveCorrect(len(pool), forced)]
	affixes, ok := domain.SplitAffixes(correct.Kanji, correct.Kana)
	if !ok || (affixes.Prefix == "" && affixes.Suffix == "") {
		return WordQuestion{}, false
	}

	// The practice set is tried first, so a learner drilling N5 mostly meets N5 distractors. A short result
	// widens to the whole table: rejecting a harder distractor still exercises the tested reading.
	options := alignedReadings(pool, correct, affixes)
	if len(options) < distractorCount {
		options = alignedReadings(q.words, correct, affixes)
	}
	if len(options) >= distractorCount {
		options = append(options[:distractorCount:distractorCount], correct.Kana)
		shuffleStrings(options)
		return WordQuestion{
			Direction: domain.WordKanjiReading,
			Set:       set,
			Prompt:    correct.Kanji,
			Answer:    correct.Kana,
			Options:   options,
			Word:      correct,
			Accepted:  []string{correct.Kana},
			Affixes:   affixes,
		}, true
	}

	if !affixes.StemIsKanjiOnly() {
		return WordQuestion{}, false
	}
	options = q.stemReadings(affixes.Reading)
	if len(options) < distractorCount {
		return WordQuestion{}, false
	}
	options = append(options[:distractorCount:distractorCount], affixes.Reading)
	shuffleStrings(options)
	return WordQuestion{
		Direction: domain.WordKanjiReading,
		Set:       set,
		Prompt:    correct.Kanji,
		Answer:    affixes.Reading,
		Options:   options,
		Word:      correct,
		Accepted:  []string{affixes.Reading},
		Affixes:   affixes,
		StemOnly:  true,
	}, true
}

// alignedReadings returns shuffled distinct readings sharing the prompt's visible kana, usable as
// aligned distractors for correct. No mora tiering: alignment already removes the length signal.
func alignedReadings(source []domain.Word, correct domain.Word, affixes domain.KanaAffixes) []string {
	seen := map[string]struct{}{correct.Kana: {}}
	out := make([]string, 0, len(source))
	for _, w := range source {
		if _, dup := seen[w.Kana]; dup {
			continue
		}
		if !affixes.SharesVisibleAffixes(w.Kana) {
			continue
		}
		seen[w.Kana] = struct{}{}
		out = append(out, w.Kana)
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// stemReadings returns shuffled distinct stem readings of the same mora count
// as answer, so length alone cannot narrow the stem-only option set.
func (q *WordQuiz) stemReadings(answer string) []string {
	morae := domain.MoraCount(answer)
	seen := map[string]struct{}{answer: {}}
	out := make([]string, 0, len(q.words))
	for _, w := range q.words {
		affixes, ok := domain.SplitAffixes(w.Kanji, w.Kana)
		if !ok || !affixes.StemIsKanjiOnly() {
			continue
		}
		if _, dup := seen[affixes.Reading]; dup {
			continue
		}
		if domain.MoraCount(affixes.Reading) != morae {
			continue
		}
		seen[affixes.Reading] = struct{}{}
		out = append(out, affixes.Reading)
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func filterHasKanji(words []domain.Word) []domain.Word {
	out := make([]domain.Word, 0, len(words))
	for _, w := range words {
		if w.HasKanji() {
			out = append(out, w)
		}
	}
	return out
}

// filterHasAudio returns words usable in listening questions
// (see domain.Word.HasAudio).
func filterHasAudio(words []domain.Word) []domain.Word {
	out := make([]domain.Word, 0, len(words))
	for _, w := range words {
		if w.HasAudio() {
			out = append(out, w)
		}
	}
	return out
}

// pickDistinctWordOptions returns four pool indices whose rendered options are pairwise distinct, correct
// answer first (pinned to forced when valid). Distractors bias toward mora-similar words (see similarWordIndices).
func (q *WordQuiz) pickDistinctWordOptions(pool []domain.Word, direction domain.WordDirection, forced int) []int {
	const k = 4
	for range 8 {
		correct := resolveCorrect(len(pool), forced)
		similar := q.distinctFrom(pool, direction, correct, similarWordIndices(pool, correct))
		idxs := pickNBiased(len(pool), k, correct, similar, maxSimilarDistractors)
		seen := make(map[string]struct{}, k)
		ok := true
		for _, idx := range idxs {
			text := q.optionText(pool[idx], direction)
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
	return q.pickDistinctFallback(pool, direction, k, forced)
}

// distinctFrom drops the candidates whose option reads the same as the correct
// word's (後 and 御 are both ご), and all but the first of any that read alike,
// so a homophone in the similar tier can never fill a slot with a duplicate.
func (q *WordQuiz) distinctFrom(pool []domain.Word, direction domain.WordDirection, correct int, candidates []int) []int {
	seen := map[string]struct{}{q.optionText(pool[correct], direction): {}}
	out := make([]int, 0, len(candidates))
	for _, idx := range candidates {
		text := q.optionText(pool[idx], direction)
		if _, dup := seen[text]; dup {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, idx)
	}
	return out
}

// pickDistinctFallback returns k indices, correct first, whose options are pairwise
// distinct, walking the pool in random order. With too few distinct options it
// tops up with repeats, as the plain pickN did, so it always returns k indices.
func (q *WordQuiz) pickDistinctFallback(pool []domain.Word, direction domain.WordDirection, k, forced int) []int {
	correct := resolveCorrect(len(pool), forced)
	order := make([]int, 0, len(pool)-1)
	for i := range pool {
		if i != correct {
			order = append(order, i)
		}
	}
	rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	out := append([]int{correct}, q.distinctFrom(pool, direction, correct, order)...)
	if len(out) >= k {
		return out[:k]
	}
	for _, idx := range order {
		if len(out) >= k {
			break
		}
		if !slices.Contains(out, idx) {
			out = append(out, idx)
		}
	}
	return out
}

// similarWordIndices returns pool indices within ±1 mora of the correct answer, closing the
// count-the-morae shortcut. A bonus tier shares the first or last mora and ranks ahead. Tiers shuffle independently.
func similarWordIndices(pool []domain.Word, correctIdx int) []int {
	correctMorae := domain.Morae(pool[correctIdx].Kana)

	var bonus, plain []int
	for i, w := range pool {
		if i == correctIdx {
			continue
		}
		morae := domain.Morae(w.Kana)
		if diff := len(correctMorae) - len(morae); diff < -1 || diff > 1 {
			continue
		}
		if sharesEdgeMora(correctMorae, morae) {
			bonus = append(bonus, i)
		} else {
			plain = append(plain, i)
		}
	}
	rand.Shuffle(len(bonus), func(i, j int) { bonus[i], bonus[j] = bonus[j], bonus[i] })
	rand.Shuffle(len(plain), func(i, j int) { plain[i], plain[j] = plain[j], plain[i] })
	return append(bonus, plain...)
}

func sharesEdgeMora(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	return a[0] == b[0] || a[len(a)-1] == b[len(b)-1]
}

func (q *WordQuiz) optionText(w domain.Word, direction domain.WordDirection) string {
	switch direction {
	case domain.WordReadingMeaning, domain.WordListening:
		return w.Gloss(q.english)
	case domain.WordMeaningReading, domain.WordListeningWord:
		return w.Kanji
	default:
		return w.Kana
	}
}

// wordAccepted lists every text an answer scores correct against. A meaning
// answer takes the gloss in either language, so a learner who switches the
// interface language mid-question is not marked wrong.
func wordAccepted(w domain.Word, direction domain.WordDirection, answer string) []string {
	switch direction {
	case domain.WordMeaningReading, domain.WordListeningWord:
		return append([]string{answer}, w.Alts...)
	case domain.WordReadingMeaning, domain.WordListening:
		accepted := []string{answer}
		for _, gloss := range []string{w.Simple, w.SimpleEN} {
			if gloss != "" && !slices.Contains(accepted, gloss) {
				accepted = append(accepted, gloss)
			}
		}
		return accepted
	}
	return []string{answer}
}

func (q *WordQuiz) promptAnswer(w domain.Word, direction domain.WordDirection) (string, string) {
	switch direction {
	case domain.WordReadingMeaning:
		return w.Kana, w.Gloss(q.english)
	case domain.WordMeaningReading:
		return w.Gloss(q.english), w.Kanji
	case domain.WordListening:
		// The prompt is the audio clip, not visible text.
		return "", w.Gloss(q.english)
	case domain.WordListeningWord:
		return "", w.Kanji
	default:
		return w.Kanji, w.Kana
	}
}
