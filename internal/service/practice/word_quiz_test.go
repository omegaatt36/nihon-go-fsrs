package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Four N5 and four N4 entries clear both pools' four-entry minimum. Every
// entry carries an Audio filename or filterHasAudio would empty the pool.
var wordPool = []domain.Word{
	{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Audio: "x.mp3", Level: domain.LevelN5},
	{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Audio: "x.mp3", Level: domain.LevelN5},
	{Kanji: "木", Kana: "き", Romaji: "ki", Simple: "tree", Audio: "x.mp3", Level: domain.LevelN5},
	{Kanji: "金", Kana: "かね", Romaji: "kane", Simple: "money", Audio: "x.mp3", Level: domain.LevelN5},
	{Kanji: "勉強", Kana: "べんきょう", Romaji: "benkyou", Simple: "study", Audio: "x.mp3", Level: domain.LevelN4},
	{Kanji: "宿題", Kana: "しゅくだい", Romaji: "shukudai", Simple: "homework", Audio: "x.mp3", Level: domain.LevelN4},
	{Kanji: "大学", Kana: "だいがく", Romaji: "daigaku", Simple: "university", Audio: "x.mp3", Level: domain.LevelN4},
	{Kanji: "試験", Kana: "しけん", Romaji: "shiken", Simple: "exam", Audio: "x.mp3", Level: domain.LevelN4},
}

func filterWords(all []domain.Word, set domain.WordSet) []domain.Word {
	out := make([]domain.Word, 0, len(all))
	for _, w := range all {
		if set.Matches(w.Level) {
			out = append(out, w)
		}
	}
	return out
}

func containsKana(words []domain.Word, s string) bool {
	for _, w := range words {
		if w.Kana == s {
			return true
		}
	}
	return false
}

func containsKanji(words []domain.Word, s string) bool {
	for _, w := range words {
		if w.Kanji == s {
			return true
		}
	}
	return false
}

func containsSimple(words []domain.Word, s string) bool {
	for _, w := range words {
		if w.Simple == s {
			return true
		}
	}
	return false
}

func TestWordQuizKanjiToReading(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordKanjiReading, domain.SetAllWords)

	if got.Direction != domain.WordKanjiReading {
		t.Fatalf("Direction = %q, want kanji_to_reading", got.Direction)
	}
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("answer %q missing from options %v", got.Answer, got.Options)
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
	if got.Prompt == "" || !containsKanji(wordPool, got.Prompt) {
		t.Fatalf("prompt %q is not a known kanji", got.Prompt)
	}
	if !containsKana(wordPool, got.Answer) {
		t.Fatalf("answer %q is not a known kana reading", got.Answer)
	}
	for _, w := range wordPool {
		if w.Kanji == got.Prompt && w.Kana != got.Answer {
			t.Fatalf("answer %q does not match reading for kanji %q (want %q)", got.Answer, got.Prompt, w.Kana)
		}
	}
	for _, opt := range got.Options {
		if !containsKana(wordPool, opt) {
			t.Fatalf("option %q is not a known kana reading", opt)
		}
	}
}

func TestWordQuizReadingToMeaning(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordReadingMeaning, domain.SetAllWords)

	if got.Direction != domain.WordReadingMeaning {
		t.Fatalf("Direction = %q, want reading_to_meaning", got.Direction)
	}
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("answer %q missing from options %v", got.Answer, got.Options)
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
	if !containsKana(wordPool, got.Prompt) {
		t.Fatalf("prompt %q is not a known kana reading", got.Prompt)
	}
	if !containsSimple(wordPool, got.Answer) {
		t.Fatalf("answer %q is not a known simple gloss", got.Answer)
	}
	for _, opt := range got.Options {
		if !containsSimple(wordPool, opt) {
			t.Fatalf("option %q is not a known simple gloss", opt)
		}
	}
}

func TestWordQuizMeaningToReading(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordMeaningReading, domain.SetAllWords)

	if got.Direction != domain.WordMeaningReading {
		t.Fatalf("Direction = %q, want meaning_to_reading", got.Direction)
	}
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("answer %q missing from options %v", got.Answer, got.Options)
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
	if !containsSimple(wordPool, got.Prompt) {
		t.Fatalf("prompt %q is not a known simple gloss", got.Prompt)
	}
	if !containsKanji(wordPool, got.Answer) {
		t.Fatalf("answer %q is not a known kanji", got.Answer)
	}
	for _, opt := range got.Options {
		if !containsKanji(wordPool, opt) {
			t.Fatalf("option %q is not a known kanji", opt)
		}
	}
}

func TestWordQuizSetN5Filters(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordKanjiReading, domain.SetN5)

	if got.Set != domain.SetN5 {
		t.Fatalf("Set = %q, want n5", got.Set)
	}
	pool := filterWords(wordPool, domain.SetN5)
	if !containsKanji(pool, got.Prompt) {
		t.Fatalf("prompt %q is not an N5 kanji", got.Prompt)
	}
	if !containsKana(pool, got.Answer) {
		t.Fatalf("answer %q is not an N5 kana", got.Answer)
	}
	for _, opt := range got.Options {
		if !containsKana(pool, opt) {
			t.Fatalf("option %q is not an N5 kana reading", opt)
		}
	}
}

func TestWordQuizSetN4Filters(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordKanjiReading, domain.SetN4)

	pool := filterWords(wordPool, domain.SetN4)
	if !containsKanji(pool, got.Prompt) {
		t.Fatalf("prompt %q is not an N4 kanji", got.Prompt)
	}
	if !containsKana(pool, got.Answer) {
		t.Fatalf("answer %q is not an N4 kana", got.Answer)
	}
	for _, opt := range got.Options {
		if !containsKana(pool, opt) {
			t.Fatalf("option %q is not an N4 kana reading", opt)
		}
	}
}

func TestWordQuizInvalidDirectionFallsBack(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordDirection("garbage"), domain.SetAllWords)
	if got.Direction != domain.WordKanjiReading {
		t.Fatalf("invalid direction should fall back to kanji_to_reading, got %q", got.Direction)
	}
}

func TestWordQuizInvalidSetFallsBackToAll(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordKanjiReading, domain.WordSet("garbage"))
	if got.Set != domain.SetAllWords {
		t.Fatalf("invalid set should fall back to all, got %q", got.Set)
	}
}

func TestWordQuizGenerateHonorsPickerForcedIndex(t *testing.T) {
	q := NewWordQuiz(wordPool)
	want := wordPool[3] // 金: HasKanji() holds, so it is valid for kanji_to_reading
	pick := func(pool []domain.Word) (int, error) {
		for i, w := range pool {
			if w.Kanji == want.Kanji {
				return i, nil
			}
		}
		return -1, nil
	}

	got := q.Generate(domain.WordKanjiReading, domain.SetAllWords, pick)
	if got.Word.Kanji != want.Kanji {
		t.Fatalf("Word.Kanji = %q, want forced pick %q", got.Word.Kanji, want.Kanji)
	}
	if got.Answer != want.Kana {
		t.Fatalf("Answer = %q, want forced pick's reading %q", got.Answer, want.Kana)
	}
}

func TestWordQuizGenerateWithPickerOutOfRangeFallsBackToRandom(t *testing.T) {
	q := NewWordQuiz(wordPool)
	pick := func([]domain.Word) (int, error) { return -1, nil }
	got := q.Generate(domain.WordKanjiReading, domain.SetAllWords, pick)
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("correct answer %q missing from options %v", got.Answer, got.Options)
	}
}

func TestWordQuizPanicsOnTinyTable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic with fewer than four words")
		}
	}()
	_ = NewWordQuiz(wordPool[:2])
}

func TestWordQuizFillsBackSetWhenTooSmall(t *testing.T) {
	// Fewer than four entries in a set must widen to SetAllWords so practice
	// never dead-ends, mirroring the kana quiz.
	tiny := []domain.Word{
		{Kanji: "猫", Kana: "ねこ", Romaji: "neko", Simple: "cat", Level: domain.LevelN5},
		{Kanji: "犬", Kana: "いぬ", Romaji: "inuffs", Simple: "dog", Level: domain.LevelN4},
		{Kanji: "鳥", Kana: "とり", Romaji: "tori", Simple: "bird", Level: domain.LevelN4},
		{Kanji: "魚", Kana: "さかな", Romaji: "sakana", Simple: "fish", Level: domain.LevelN5},
	}
	q := NewWordQuiz(tiny)
	got := q.Generate(domain.WordKanjiReading, domain.SetN5)
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4 after widening", len(got.Options))
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
}

func TestWordQuizCarriesWordForRender(t *testing.T) {
	src := domain.Word{
		Kanji: "雨", Kana: "あめ", Romaji: "ame", Simple: "rain",
		ExampleJP: "exj", ExampleEN: "exe", Audio: "a.mp3", Level: domain.LevelN5,
	}
	override := append([]domain.Word(nil), src)
	override = append(override, wordPool[:7]...)
	q2 := NewWordQuiz(override)
	got := q2.Generate(domain.WordKanjiReading, domain.SetAllWords)
	// Word must stay the picked word so the result can show every
	// field regardless of direction.
	if got.Word.Kanji == "" {
		t.Fatal("Word field should be populated")
	}
	if got.Word.Kana == "" {
		t.Fatal("Word field should carry kana")
	}
	if got.Word.Audio == "" && got.Word.Kanji == "雨" {
		t.Fatal("expected audio to be carried through for 雨")
	}
}

// Without the HasKanji filter, roughly one in ten kanji_to_reading questions
// degenerates into matching a Kanji==Kana prompt against itself.
func TestWordQuizKanjiToReadingNeverDegenerate(t *testing.T) {
	q := NewWordQuiz(testutil.Words())
	for i := range 500 {
		got := q.Generate(domain.WordKanjiReading, domain.SetAllWords)
		if got.Prompt == got.Answer {
			t.Fatalf("draw %d: Prompt == Answer == %q (word %+v)", i, got.Prompt, got.Word)
		}
	}
}

// A crafted kana-heavy pool keeps the assertion independent of how many
// degenerate entries the real table happens to carry today.
func TestWordQuizKanjiToReadingFiltersKanaOnlyPool(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "あれ", Kana: "あれ", Romaji: "are", Simple: "that", Level: domain.LevelN5}, // Kanji == Kana
		{Kanji: "ああ", Kana: "ああ", Romaji: "aa", Simple: "oh", Level: domain.LevelN5},    // Kanji == Kana
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Level: domain.LevelN5},
		{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Level: domain.LevelN5},
		{Kanji: "木", Kana: "き", Romaji: "ki", Simple: "tree", Level: domain.LevelN5},
		{Kanji: "金", Kana: "かね", Romaji: "kane", Simple: "money", Level: domain.LevelN5},
	}
	q := NewWordQuiz(pool)
	for i := range 100 {
		got := q.Generate(domain.WordKanjiReading, domain.SetAllWords)
		if got.Prompt == got.Answer {
			t.Fatalf("draw %d: Prompt == Answer == %q, HasKanji filter did not exclude it", i, got.Prompt)
		}
		if got.Prompt == "あれ" || got.Prompt == "ああ" {
			t.Fatalf("draw %d: kana-only entry %q was drawn as the prompt", i, got.Prompt)
		}
	}
}

// Statistical by design: one distractor is always plain-random and real draws
// measure near 9%, so the 30% ceiling leaves headroom while catching regressions.
func TestWordQuizKanjiToReadingMoraCountsNotSeparable(t *testing.T) {
	q := NewWordQuiz(testutil.Words())
	var total, separable int
	for range 500 {
		got := q.Generate(domain.WordKanjiReading, domain.SetAllWords)
		total++
		counts := make(map[int]int, len(got.Options))
		for _, opt := range got.Options {
			counts[domain.MoraCount(opt)]++
		}
		if len(counts) == len(got.Options) {
			separable++
		}
	}
	if pct := float64(separable) / float64(total) * 100; pct > 30 {
		t.Fatalf("%.1f%% of %d kanji_to_reading draws had four pairwise-mora-count-distinct options (answer findable by length alone), want <= 30%%", pct, total)
	}
}

func TestSimilarWordIndicesWithinOneMora(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "誰", Kana: "だれ", Simple: "who", Level: domain.LevelN5},          // 2 morae — correct
		{Kanji: "火", Kana: "ひ", Simple: "fire", Level: domain.LevelN5},          // 1 mora — within ±1
		{Kanji: "水", Kana: "みず", Simple: "water", Level: domain.LevelN5},        // 2 morae — within ±1
		{Kanji: "顔", Kana: "かお", Simple: "face", Level: domain.LevelN5},         // 2 morae — within ±1
		{Kanji: "飲物", Kana: "のみもの", Simple: "drink", Level: domain.LevelN5},     // 4 morae — too far
		{Kanji: "飛行機", Kana: "ひこうき", Simple: "airplane", Level: domain.LevelN5}, // 4 morae — too far
	}
	got := similarWordIndices(pool, 0)
	if len(got) != 3 {
		t.Fatalf("similarWordIndices = %v (len %d), want exactly the 3 within-±1-mora indices {1,2,3}", got, len(got))
	}
	for _, want := range []int{1, 2, 3} {
		if !slices.Contains(got, want) {
			t.Fatalf("similarWordIndices = %v, missing expected index %d", got, want)
		}
	}
	for _, tooFar := range []int{4, 5} {
		if slices.Contains(got, tooFar) {
			t.Fatalf("similarWordIndices = %v, must not include index %d (4 morae, outside ±1 of 2)", got, tooFar)
		}
	}
}

func TestSimilarWordIndicesPrefersSharedEdgeMora(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "会う", Kana: "あう", Simple: "to meet", Level: domain.LevelN5}, // correct, 2 morae
		{Kanji: "居る", Kana: "いる", Simple: "to be", Level: domain.LevelN5},   // 2 morae, no shared edge — plain tier
		{Kanji: "青い", Kana: "あおい", Simple: "blue", Level: domain.LevelN5},   // 3 morae (within ±1), shares first mora あ — bonus tier
	}
	got := similarWordIndices(pool, 0)
	if len(got) != 2 {
		t.Fatalf("similarWordIndices = %v, want both candidates", got)
	}
	if got[0] != 2 {
		t.Fatalf("similarWordIndices = %v, want the shared-edge-mora candidate (index 2) first", got)
	}
}

// 六つ stays out on purpose: at 3 morae it sits within ±1 of だれ and would
// defeat this fixture. Everything below is 2+ morae away.
func TestSimilarWordIndicesEmptyPoolNeverPanics(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "誰", Kana: "だれ", Simple: "who", Level: domain.LevelN5},            // 2 morae — correct
		{Kanji: "飲物", Kana: "のみもの", Simple: "drink", Level: domain.LevelN5},       // 4 morae
		{Kanji: "飛行機", Kana: "ひこうき", Simple: "airplane", Level: domain.LevelN5},   // 4 morae
		{Kanji: "新聞紙", Kana: "しんぶんし", Simple: "newspaper", Level: domain.LevelN5}, // 5 morae
	}
	got := similarWordIndices(pool, 0)
	if len(got) != 0 {
		t.Fatalf("similarWordIndices = %v, want empty — nothing in this pool is within ±1 mora of だれ", got)
	}
}

func TestWordQuizGenerateWithThinSimilarPoolNeverPanics(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "誰", Kana: "だれ", Simple: "who", Level: domain.LevelN5},
		{Kanji: "飲物", Kana: "のみもの", Simple: "drink", Level: domain.LevelN5},
		{Kanji: "飛行機", Kana: "ひこうき", Simple: "airplane", Level: domain.LevelN5},
		{Kanji: "六つ", Kana: "むっつ", Simple: "six", Level: domain.LevelN5},
	}
	q := NewWordQuiz(pool)
	for range 50 {
		got := q.Generate(domain.WordKanjiReading, domain.SetAllWords)
		if len(got.Options) != 4 {
			t.Fatalf("Options has %d entries, want 4", len(got.Options))
		}
		if hasDuplicates(got.Options) {
			t.Fatalf("options contain duplicates: %v", got.Options)
		}
	}
}

// Accepted lists the primary kanji followed by Alts, so typed scoring can
// accept 逢う when the primary form is 会う.
func TestWordQuizAcceptedMeaningToReadingIncludesAlts(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "会う", Kana: "あう", Romaji: "au", Simple: "to meet", Level: domain.LevelN5, Alts: []string{"逢う", "遭う"}},
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Level: domain.LevelN5},
		{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Level: domain.LevelN5},
		{Kanji: "木", Kana: "き", Romaji: "ki", Simple: "tree", Level: domain.LevelN5},
	}
	q := NewWordQuiz(pool)
	for range 200 {
		got := q.Generate(domain.WordMeaningReading, domain.SetAllWords)
		if got.Answer != "会う" {
			continue
		}
		want := []string{"会う", "逢う", "遭う"}
		if !slices.Equal(got.Accepted, want) {
			t.Fatalf("Accepted = %v, want %v", got.Accepted, want)
		}
		return
	}
	t.Fatal("会う was never drawn as the correct answer in 200 attempts")
}

// Alts hold alternate kanji spellings, meaningless against a kana reading or
// an English gloss, so Accepted stays [Answer] there.
func TestWordQuizAcceptedSingleElementForOtherDirections(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "会う", Kana: "あう", Romaji: "au", Simple: "to meet", Level: domain.LevelN5, Alts: []string{"逢う", "遭う"}},
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Level: domain.LevelN5},
		{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Level: domain.LevelN5},
		{Kanji: "木", Kana: "き", Romaji: "ki", Simple: "tree", Level: domain.LevelN5},
	}
	q := NewWordQuiz(pool)
	for _, dir := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning} {
		got := q.Generate(dir, domain.SetAllWords)
		if !slices.Equal(got.Accepted, []string{got.Answer}) {
			t.Fatalf("direction %s: Accepted = %v, want [%q]", dir, got.Accepted, got.Answer)
		}
	}
}

// The audio clip is the entire visible prompt, so Prompt stays empty and no
// field may leak kana through Affixes.
func TestWordQuizListening(t *testing.T) {
	q := NewWordQuiz(wordPool)
	got := q.Generate(domain.WordListening, domain.SetAllWords)

	if got.Direction != domain.WordListening {
		t.Fatalf("Direction = %q, want listening", got.Direction)
	}
	if got.Prompt != "" {
		t.Errorf("Prompt = %q, want empty (audio is the prompt, not visible text)", got.Prompt)
	}
	if got.Answer == "" {
		t.Fatal("Answer is empty")
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("answer %q missing from options %v", got.Answer, got.Options)
	}
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
	// Listening is choice-only with no canonical typed answer, so Accepted
	// stays exactly [Answer].
	if !slices.Equal(got.Accepted, []string{got.Answer}) {
		t.Errorf("Accepted = %v, want [%q] (listening is choice-only)", got.Accepted, got.Answer)
	}
	if (got.Affixes != domain.KanaAffixes{}) {
		t.Errorf("Affixes = %+v, want zero (listening prompt exposes no kana)", got.Affixes)
	}
	if got.StemOnly {
		t.Error("StemOnly = true, want false (listening never takes the stem-only shape)")
	}
	// filterHasAudio already gates this. Pin it anyway so a future relaxation
	// of that filter fails here too.
	if got.Word.Audio == "" {
		t.Errorf("Word.Audio is empty for %+v, listening direction must always pick an audio-bearing word", got.Word)
	}
	for _, opt := range got.Options {
		if !containsSimple(wordPool, opt) {
			t.Errorf("option %q is not a known simple gloss", opt)
		}
	}
}

// Half the pool lacks audio, but the audio-bearing half still clears the
// four-entry minimum, so widening can never mask a broken filter.
func TestWordQuizListeningExcludesAudioLess(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "木", Kana: "き", Romaji: "ki", Simple: "tree", Level: domain.LevelN5},     // no Audio
		{Kanji: "金", Kana: "かね", Romaji: "kane", Simple: "money", Level: domain.LevelN5}, // no Audio
		{Kanji: "勉強", Kana: "べんきょう", Romaji: "benkyou", Simple: "study", Audio: "a.mp3", Level: domain.LevelN4},
		{Kanji: "宿題", Kana: "しゅくだい", Romaji: "shukudai", Simple: "homework", Audio: "a.mp3", Level: domain.LevelN4},
	}
	q := NewWordQuiz(pool)
	for i := range 200 {
		got := q.Generate(domain.WordListening, domain.SetAllWords)
		if got.Word.Audio == "" {
			t.Fatalf("draw %d: picked word %+v has no audio; filterHasAudio let it through", i, got.Word)
		}
	}
}

// Regression pin: a prompt like 晴れる leaked れる, so matching visible suffixes
// alone found the answer. Every word runs through Generate to cover all shapes.
func TestWordQuizNoOkuriganaLeak(t *testing.T) {
	words := testutil.Words()
	q := NewWordQuiz(words)

	for _, set := range []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetAllWords} {
		t.Run(set.Label(), func(t *testing.T) {
			var stemOnly int
			pool := filterHasKanji(filterWords(words, set))
			for _, w := range pool {
				got := q.Generate(domain.WordKanjiReading, set, Focus[domain.Word](w.ItemKey()))
				if got.Word.ItemKey() != w.ItemKey() {
					t.Fatalf("%s: focus picker drew %+v instead", w.Kanji, got.Word)
				}
				if got.StemOnly {
					stemOnly++
				}
				assertNoLeak(t, got)
			}
			if stemOnly == 0 {
				t.Errorf("no word in %s took the stem-only shape — the fallback is untested here", set.Label())
			}
			t.Logf("%s: %d words, %d asked stem-only", set.Label(), len(pool), stemOnly)
		})
	}
}

func assertNoLeak(t *testing.T, q WordQuestion) {
	t.Helper()

	if len(q.Options) != 4 {
		t.Fatalf("%s: got %d options, want 4", q.Prompt, len(q.Options))
	}
	seen := map[string]struct{}{}
	for _, opt := range q.Options {
		if _, dup := seen[opt]; dup {
			t.Fatalf("%s: duplicate option %q in %v", q.Prompt, opt, q.Options)
		}
		seen[opt] = struct{}{}
	}
	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("%s: answer %q missing from options %v", q.Prompt, q.Answer, q.Options)
	}

	if q.StemOnly {
		if q.Answer != q.Affixes.Reading {
			t.Fatalf("%s: stem-only answer %q != stem reading %q", q.Prompt, q.Answer, q.Affixes.Reading)
		}
		morae := domain.MoraCount(q.Answer)
		for _, opt := range q.Options {
			if domain.MoraCount(opt) != morae {
				t.Fatalf("%s: stem-only option %q has %d morae, answer %q has %d — length narrows the choice",
					q.Prompt, opt, domain.MoraCount(opt), q.Answer, morae)
			}
		}
		return
	}

	if q.Affixes.Prefix == "" && q.Affixes.Suffix == "" {
		return // the prompt exposes no kana, so there is nothing to leak
	}
	for _, opt := range q.Options {
		if !q.Affixes.SharesVisibleAffixes(opt) {
			t.Fatalf("%s (prefix %q suffix %q): option %q doesn't carry the prompt's visible kana, "+
				"so the answer is findable without reading the kanji: %v",
				q.Prompt, q.Affixes.Prefix, q.Affixes.Suffix, opt, q.Options)
		}
	}
}

// GenerateFiltered must never serve a word the filter removed, across every
// direction and draw: filtered-out (known-marked) words
// must not resurface via any fallback path.
func TestWordQuizGenerateFilteredExcludesFilteredWords(t *testing.T) {
	q := NewWordQuiz(wordPool)
	exclude := map[string]struct{}{
		"水\tみず":     {},
		"勉強\tべんきょう": {},
	}
	filter := func(pool []domain.Word) []domain.Word {
		out := make([]domain.Word, 0, len(pool))
		for _, w := range pool {
			if _, known := exclude[w.ItemKey()]; known {
				continue
			}
			out = append(out, w)
		}
		return out
	}

	for _, dir := range []domain.WordDirection{
		domain.WordKanjiReading, domain.WordReadingMeaning,
		domain.WordMeaningReading, domain.WordListening,
	} {
		for range 200 {
			got, ok := q.GenerateFiltered(dir, domain.SetAllWords, filter)
			if !ok {
				t.Fatalf("GenerateFiltered(%s) ok = false, want true (six words remain)", dir)
			}
			if _, known := exclude[got.Word.ItemKey()]; known {
				t.Fatalf("GenerateFiltered(%s) picked a filtered-out word: %+v", dir, got.Word)
			}
		}
	}
}

// A filtered pool below four words is "nothing to select": ok=false, and the
// pre-filter table must NOT be substituted (that would resurrect filtered-out
// words — the exact leak this closes).
func TestWordQuizGenerateFilteredSmallPoolReportsNothing(t *testing.T) {
	q := NewWordQuiz(wordPool)
	// Keep only three N5 words: below the four-entry minimum.
	filter := func(pool []domain.Word) []domain.Word {
		out := make([]domain.Word, 0, 3)
		for _, w := range pool {
			if w.Level == domain.LevelN5 && w.Kanji != "金" {
				out = append(out, w)
			}
		}
		return out
	}

	got, ok := q.GenerateFiltered(domain.WordReadingMeaning, domain.SetAllWords, filter)
	if ok {
		t.Fatalf("GenerateFiltered = (%+v, true), want ok=false when the filtered pool holds three words", got)
	}
	if got.Word.Kanji != "" {
		t.Errorf("zero question expected on ok=false, got word %+v", got.Word)
	}
}

// A nil filter must leave GenerateFiltered's selection to the full set-filtered
// pool: the marks-free caller sees identical behavior to Generate.
func TestWordQuizGenerateFilteredNilFilterServesAllSets(t *testing.T) {
	q := NewWordQuiz(wordPool)
	for range 100 {
		got, ok := q.GenerateFiltered(domain.WordReadingMeaning, domain.SetN4, nil)
		if !ok {
			t.Fatal("GenerateFiltered(nil filter) ok = false, want true")
		}
		if got.Word.Level != domain.LevelN4 {
			t.Fatalf("GenerateFiltered(N4) picked word from %s", got.Word.Level)
		}
	}
}

// Regression pin: 後 and 御 both read ご, and the one-mora similar tier kept
// drawing 御, so after eight retries the fallback shipped ご twice.
func TestWordQuizHomophoneNeverDuplicates(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "後", Kana: "ご", Simple: "after", Level: domain.LevelN4},
		{Kanji: "御", Kana: "ご", Simple: "honorific", Level: domain.LevelN4},
		{Kanji: "語", Kana: "ご", Simple: "language", Level: domain.LevelN4},
		{Kanji: "利用", Kana: "りよう", Simple: "use", Level: domain.LevelN4},
		{Kanji: "漬物", Kana: "つけもの", Simple: "pickles", Level: domain.LevelN4},
		{Kanji: "事", Kana: "こと", Simple: "thing", Level: domain.LevelN4},
	}
	q := NewWordQuiz(pool)
	for i := range 500 {
		got := q.Generate(domain.WordKanjiReading, domain.SetAllWords, Focus[domain.Word](pool[0].ItemKey()))
		seen := map[string]bool{}
		for _, o := range got.Options {
			if seen[o] {
				t.Fatalf("draw %d: duplicate option %q in %v", i, o, got.Options)
			}
			seen[o] = true
		}
	}
}

func TestWordQuizInEnglish(t *testing.T) {
	words := []domain.Word{
		{Kanji: "お金", Kana: "おかね", Simple: "[名]錢", SimpleEN: "[n] money", Level: domain.LevelN5},
		{Kanji: "花", Kana: "はな", Simple: "[名]花", SimpleEN: "[n] flower", Level: domain.LevelN5},
		{Kanji: "箱", Kana: "はこ", Simple: "[名]箱子", SimpleEN: "[n] box", Level: domain.LevelN5},
		{Kanji: "本", Kana: "ほん", Simple: "[名]書", Level: domain.LevelN5},
	}
	quiz := NewWordQuiz(words)
	tests := []struct {
		name    string
		english bool
		key     string
		want    string
	}{
		{"english gloss in english", true, "お金\tおかね", "[n] money"},
		{"chinese gloss in chinese", false, "お金\tおかね", "[名]錢"},
		{"chinese gloss without an english one", true, "本\tほん", "[名]書"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quiz.InEnglish(tt.english).Generate(domain.WordReadingMeaning, domain.SetN5, Focus[domain.Word](tt.key))
			if q.Answer != tt.want || !slices.Contains(q.Options, tt.want) {
				t.Fatalf("answer %q options %v, want %q among them", q.Answer, q.Options, tt.want)
			}
			for _, option := range q.Options {
				for _, w := range words {
					if w.SimpleEN != "" && option == w.Gloss(!tt.english) {
						t.Errorf("option %q is in the other language", option)
					}
				}
			}
			prompt := quiz.InEnglish(tt.english).Generate(domain.WordMeaningReading, domain.SetN5, Focus[domain.Word](tt.key))
			if prompt.Prompt != tt.want {
				t.Errorf("meaning prompt = %q, want %q", prompt.Prompt, tt.want)
			}
		})
	}
}

// A meaning answer scores in either language, so switching the interface
// language between question and answer does not mark the learner wrong.
func TestWordQuizAnswerAcceptsBothGlosses(t *testing.T) {
	words := []domain.Word{
		{Kanji: "お金", Kana: "おかね", Simple: "[名]錢", SimpleEN: "[n] money", Level: domain.LevelN5},
		{Kanji: "花", Kana: "はな", Simple: "[名]花", Level: domain.LevelN5},
		{Kanji: "箱", Kana: "はこ", Simple: "[名]箱子", Level: domain.LevelN5},
		{Kanji: "本", Kana: "ほん", Simple: "[名]書", Level: domain.LevelN5},
	}
	for _, english := range []bool{false, true} {
		q, ok := NewWordQuiz(words).InEnglish(english).Answer("お金\tおかね", domain.WordReadingMeaning, false)
		if !ok {
			t.Fatal("Answer did not find the word")
		}
		if want := []string{words[0].Gloss(english), words[0].Gloss(!english)}; !slices.Equal(q.Accepted, want) {
			t.Errorf("english=%v: Accepted = %v, want %v", english, q.Accepted, want)
		}
	}
}

func TestWordQuizGenerateByShapeAsksEachWordItsOwnWay(t *testing.T) {
	pool := slices.Concat(wordPool[:4], []domain.Word{
		{Kanji: "あれ", Kana: "あれ", Romaji: "are", Simple: "that", Level: domain.LevelN5},
		{Kanji: "ここ", Kana: "ここ", Romaji: "koko", Simple: "here", Level: domain.LevelN5},
	})
	q := NewWordQuiz(pool)
	first := func(domain.WordDirection) PickFunc[domain.Word] {
		return func([]domain.Word) (int, error) { return 0, nil }
	}
	shapes := map[domain.WordDirection]bool{}
	for range 100 {
		got, ok, err := q.GenerateByShape(domain.WordByShape, domain.SetN5, nil, nil, first)
		if err != nil || !ok {
			t.Fatal("GenerateByShape found nothing")
		}
		shapes[got.Direction] = true
		switch got.Direction {
		case domain.WordKanjiReading:
			if !got.Word.HasKanji() {
				t.Fatalf("kana-only %q asked for its reading", got.Word.Kana)
			}
		case domain.WordReadingMeaning:
			if got.Word.HasKanji() || len(got.Options) != 4 {
				t.Fatalf("%q asked for its meaning with options %v", got.Word.Kanji, got.Options)
			}
		default:
			t.Fatalf("direction = %s", got.Direction)
		}
	}
	if !shapes[domain.WordKanjiReading] || !shapes[domain.WordReadingMeaning] {
		t.Errorf("shapes asked = %v, want both", shapes)
	}
}

func TestWordQuizGenerateByShapeTriesTheOtherShape(t *testing.T) {
	q := NewWordQuiz(slices.Concat(wordPool[:4], []domain.Word{{Kanji: "あれ", Kana: "あれ", Romaji: "are", Simple: "that", Level: domain.LevelN5}}))
	var asked []domain.WordDirection
	onlyKana := func(d domain.WordDirection) PickFunc[domain.Word] {
		asked = append(asked, d)
		return func([]domain.Word) (int, error) {
			if d == domain.WordKanjiReading {
				return -1, nil
			}
			return 0, nil
		}
	}
	for range 20 {
		got, ok, err := q.GenerateByShape(domain.WordByShape, domain.SetN5, nil, nil, onlyKana)
		if err != nil || !ok || got.Word.Kana != "あれ" || got.Direction != domain.WordReadingMeaning {
			t.Fatalf("got %+v ok=%v, want あれ asked for its meaning", got, ok)
		}
	}
	if !slices.Contains(asked, domain.WordKanjiReading) {
		t.Error("the kanji shape was never tried")
	}
	none := func(domain.WordDirection) PickFunc[domain.Word] {
		return func([]domain.Word) (int, error) { return -1, nil }
	}
	if _, ok, err := q.GenerateByShape(domain.WordByShape, domain.SetN5, nil, nil, none); ok || err != nil {
		t.Error("GenerateByShape returned a question with nothing eligible")
	}
}

func TestWordQuizGenerateByShapeAsksFalseFriendsTheirMeaning(t *testing.T) {
	friend := domain.Word{Kanji: "手紙", Kana: "てがみ", Romaji: "tegami", Simple: "letter", Level: domain.LevelN5, FalseFriend: "not toilet paper"}
	q := NewWordQuiz(slices.Concat(wordPool[:4], []domain.Word{friend}))
	pickFriend := func(domain.WordDirection) PickFunc[domain.Word] {
		return func(pool []domain.Word) (int, error) {
			return slices.IndexFunc(pool, func(w domain.Word) bool { return w.Kanji == "手紙" }), nil
		}
	}
	// The meaning shape goes first with odds 1 in 6 here (one meaning word
	// beside five kanji words), so 60 tries missed it about once in 56,000
	// runs; 300 tries make a miss vanishingly rare.
	asked := map[domain.WordDirection]bool{}
	for range 300 {
		got, ok, err := q.GenerateByShape(domain.WordByShape, domain.SetN5, nil, nil, pickFriend)
		if err != nil || !ok || got.Word.Kanji != "手紙" {
			t.Fatalf("got %+v ok=%v, want 手紙", got, ok)
		}
		asked[got.Direction] = true
	}
	if !asked[domain.WordKanjiReading] || !asked[domain.WordReadingMeaning] {
		t.Errorf("手紙 asked = %v, want both its reading and its meaning", asked)
	}
	// Kanji → reading asks only kana-only words their meaning.
	for range 20 {
		got, ok, err := q.GenerateByShape(domain.WordKanjiReading, domain.SetN5, nil, nil, pickFriend)
		if err != nil || !ok || got.Direction != domain.WordKanjiReading {
			t.Fatalf("got %+v ok=%v err=%v, want 手紙 asked for its reading", got, ok, err)
		}
	}
}

// Listening → word plays the word and asks which written word was said. A
// homophone such as 箸 for 橋 can never be an option, because no listener could
// tell the two apart.
func TestWordQuizListeningToWordAsksTheSpellingWithoutHomophones(t *testing.T) {
	words := []domain.Word{
		{Kanji: "橋", Kana: "はし", Simple: "bridge", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "箸", Kana: "はし", Simple: "chopsticks", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "端", Kana: "はし", Simple: "edge", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "花", Kana: "はな", Simple: "flower", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "鼻", Kana: "はな", Simple: "nose", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "山", Kana: "やま", Simple: "mountain", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "川", Kana: "かわ", Simple: "river", Audio: "a.mp3", Level: domain.LevelN5},
		{Kanji: "空", Kana: "そら", Simple: "sky", Level: domain.LevelN5},
		{Kanji: "テレビ", Kana: "テレビ", Simple: "television", Audio: "a.mp3", Level: domain.LevelN5},
	}
	q := NewWordQuiz(words)
	for range 50 {
		question, ok, err := q.GeneratePlanned(domain.WordListeningWord, domain.SetN5, nil, Focus[domain.Word]("橋\tはし"))
		if err != nil || !ok {
			t.Fatal("GeneratePlanned: no question for 橋")
		}
		if question.Prompt != "" || question.Answer != "橋" || question.Word.Kanji != "橋" {
			t.Fatalf("question = prompt %q answer %q, want the clip as prompt and 橋 as answer", question.Prompt, question.Answer)
		}
		if len(question.Options) != optionCount || !slices.Contains(question.Options, "橋") {
			t.Fatalf("options = %v, want four with 橋", question.Options)
		}
		for _, option := range question.Options {
			switch option {
			case "箸", "端":
				t.Fatalf("options = %v hold a homophone of 橋", question.Options)
			case "空", "テレビ":
				t.Fatalf("options = %v hold a word with no clip or no kanji", question.Options)
			}
		}
	}
	if _, ok, err := q.GeneratePlanned(domain.WordListeningWord, domain.SetN5, nil, Focus[domain.Word]("空\tそら")); ok || err != nil {
		t.Error("GeneratePlanned asked 空, which has no clip")
	}
}
