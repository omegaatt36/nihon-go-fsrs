package jpquiz

import (
	"math/rand/v2"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type WordQuestion struct {
	Direction domain.WordDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	Options   []string
	Word      domain.Word
	Accepted  []string
	Affixes   domain.KanaAffixes
	StemOnly  bool
}

type WordQuiz struct {
	words   []domain.Word
	english bool
}

func NewWordQuiz(words []domain.Word) *WordQuiz {
	if len(words) < 4 {
		panic("wordquiz: need at least four words to build choices")
	}
	return &WordQuiz{words: words}
}

func (q *WordQuiz) With(extra []domain.Word) *WordQuiz {
	if len(extra) == 0 {
		return q
	}
	return &WordQuiz{words: slices.Concat(q.words, extra), english: q.english}
}

func (q *WordQuiz) InEnglish(english bool) *WordQuiz {
	if !english || q.english {
		return q
	}
	return &WordQuiz{words: q.words, english: true}
}

func (q *WordQuiz) Generate(direction domain.WordDirection, set domain.WordSet, pick ...practice.PickFunc[domain.Word]) WordQuestion {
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

	forced, _ := resolveForced(pool, pick)
	return q.question(pool, set, direction, forced)
}

func (q *WordQuiz) directionPool(pool []domain.Word, direction domain.WordDirection) []domain.Word {
	if direction == domain.WordKanjiReading || direction == domain.WordListeningWord {
		pool = filterHasKanji(pool)
	}
	if direction.Listening() {
		pool = filterHasAudio(pool)
	}
	return pool
}

func (q *WordQuiz) GenerateFiltered(direction domain.WordDirection, set domain.WordSet, filter domain.WordFilter, pick ...practice.PickFunc[domain.Word]) (WordQuestion, bool) {
	question, ok, _ := q.generateFiltered(direction, set, filter, false, pick...)
	return question, ok
}

func (q *WordQuiz) GenerateByShape(mode domain.WordDirection, set domain.WordSet, filter domain.WordFilter, next map[string]bool, pickFor func(domain.WordDirection) practice.PickFunc[domain.Word]) (WordQuestion, bool, error) {
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := q.filterBySet(set)
	if filter != nil {
		pool = filter(pool)
	}
	kanji := filterHasKanji(pool)
	meaning := slices.DeleteFunc(slices.Clone(pool), func(w domain.Word) bool {
		return w.HasKanji() && (mode != domain.WordByShape || !w.IsFalseFriend())
	})
	type shape struct {
		direction   domain.WordDirection
		words       []domain.Word
		distractors [][]domain.Word
	}
	shapes := []shape{
		{domain.WordKanjiReading, kanji, [][]domain.Word{filterHasKanji(q.words)}},
		{domain.WordReadingMeaning, meaning, [][]domain.Word{pool, q.words}},
	}
	asked := func(w domain.Word) bool { return next[w.ItemKey()] }
	askedKanji, askedMeaning := slices.ContainsFunc(kanji, asked), slices.ContainsFunc(meaning, asked)
	total := len(kanji) + len(meaning)
	meaningFirst := total > 0 && rand.IntN(total) < len(meaning)
	if askedKanji != askedMeaning {
		meaningFirst = askedMeaning
	}
	if meaningFirst {
		slices.Reverse(shapes)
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
		if len(questionPool) < practice.OptionCount {
			continue
		}
		return q.question(questionPool, set, sh.direction, i), true, nil
	}
	return WordQuestion{}, false, nil
}

func widenPool(words []domain.Word, more ...[]domain.Word) []domain.Word {
	out := slices.Clone(words)
	seen := make(map[string]bool, len(words))
	for _, w := range words {
		seen[w.ItemKey()] = true
	}
	for _, source := range more {
		if len(out) >= practice.OptionCount*4 {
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

func (q *WordQuiz) GeneratePlanned(direction domain.WordDirection, set domain.WordSet, filter domain.WordFilter, pick practice.PickFunc[domain.Word]) (WordQuestion, bool, error) {
	return q.generateFiltered(direction, set, filter, true, pick)
}

func (q *WordQuiz) generateFiltered(direction domain.WordDirection, set domain.WordSet, filter domain.WordFilter, requirePick bool, pick ...practice.PickFunc[domain.Word]) (WordQuestion, bool, error) {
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

func resolveForced(pool []domain.Word, pick []practice.PickFunc[domain.Word]) (int, error) {
	if len(pick) > 0 && pick[0] != nil {
		return pick[0](pool)
	}
	return -1, nil
}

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
	practice.ShuffleOptions(options)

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

func (q *WordQuiz) withoutHomophones(pool []domain.Word, forced int) ([]domain.Word, int) {
	correct := pool[resolveCorrect(len(pool), forced)]
	soundsDifferent := func(words []domain.Word) []domain.Word {
		return slices.DeleteFunc(slices.Clone(words), func(w domain.Word) bool { return w.Kana == correct.Kana })
	}
	out := widenPool([]domain.Word{correct}, soundsDifferent(pool))
	if len(out) < practice.OptionCount {
		out = widenPool(out, soundsDifferent(filterHasKanji(q.words)))
	}
	return out, 0
}

func (q *WordQuiz) filterBySet(s domain.WordSet) []domain.Word {
	return filterWordsBySet(q.words, s)
}

func (q *WordQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, w := range pool {
		keys[i] = w.ItemKey()
	}
	return keys
}

func (q *WordQuiz) generateKanjiReading(pool []domain.Word, set domain.WordSet, forced int) (WordQuestion, bool) {
	correct := pool[resolveCorrect(len(pool), forced)]
	affixes, ok := domain.SplitAffixes(correct.Kanji, correct.Kana)
	if !ok || (affixes.Prefix == "" && affixes.Suffix == "") {
		return WordQuestion{}, false
	}

	options := alignedReadings(pool, correct, affixes)
	if len(options) < practice.DistractorCount {
		options = alignedReadings(q.words, correct, affixes)
	}
	if len(options) >= practice.DistractorCount {
		options = append(options[:practice.DistractorCount:practice.DistractorCount], correct.Kana)
		practice.ShuffleOptions(options)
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
	if len(options) < practice.DistractorCount {
		return WordQuestion{}, false
	}
	options = append(options[:practice.DistractorCount:practice.DistractorCount], affixes.Reading)
	practice.ShuffleOptions(options)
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

func filterHasAudio(words []domain.Word) []domain.Word {
	out := make([]domain.Word, 0, len(words))
	for _, w := range words {
		if w.HasAudio() {
			out = append(out, w)
		}
	}
	return out
}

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
		return "", w.Gloss(q.english)
	case domain.WordListeningWord:
		return "", w.Kanji
	default:
		return w.Kanji, w.Kana
	}
}
