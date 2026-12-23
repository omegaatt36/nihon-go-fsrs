package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// The legacy single-set tests practice against seion only, keeping their
// assertions valid after the newer sets joined the tables.
const seionPool = domain.SetSeion

func TestGenerateHiraganaQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, seionPool)

	if q.Mode != domain.ModeHiragana {
		t.Errorf("Mode = %q, want hiragana", q.Mode)
	}
	if q.Direction != domain.DirectionForward {
		t.Errorf("Direction = %q, want forward", q.Direction)
	}
	if len(q.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(q.Options))
	}

	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("correct answer %q missing from options %v", q.Answer, q.Options)
	}

	if q.Prompt != q.Romaji {
		t.Fatalf("prompt %q should equal romaji %q in forward mode", q.Prompt, q.Romaji)
	}
	if q.Answer != q.Glyph {
		t.Fatalf("answer %q should equal glyph %q in forward mode", q.Answer, q.Glyph)
	}

	pool := filterPool(domain.All, seionPool)
	if !containsHiragana(pool, q.Answer) {
		t.Fatalf("answer %q is not a known seion hiragana", q.Answer)
	}
	if hasDuplicates(q.Options) {
		t.Fatalf("options contain duplicates: %v", q.Options)
	}
	for _, opt := range q.Options {
		if !containsHiragana(pool, opt) {
			t.Fatalf("option %q is not a known seion hiragana", opt)
		}
	}
	if romajiFor(pool, domain.ModeHiragana, q.Answer) != q.Romaji {
		t.Fatalf("romaji %q does not match answer %q", q.Romaji, q.Answer)
	}
}

func TestGenerateReverseQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionReverse, seionPool)

	if q.Direction != domain.DirectionReverse {
		t.Fatalf("Direction = %q, want reverse", q.Direction)
	}
	if len(q.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(q.Options))
	}
	if q.Prompt != q.Glyph {
		t.Fatalf("prompt %q should equal glyph %q in reverse mode", q.Prompt, q.Glyph)
	}
	if q.Answer != q.Romaji {
		t.Fatalf("answer %q should equal romaji %q in reverse mode", q.Answer, q.Romaji)
	}

	pool := filterPool(domain.All, seionPool)
	if !containsHiragana(pool, q.Prompt) {
		t.Fatalf("prompt %q is not a known seion hiragana", q.Prompt)
	}
	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("correct answer %q missing from options %v", q.Answer, q.Options)
	}
	if hasDuplicates(q.Options) {
		t.Fatalf("options contain duplicates: %v", q.Options)
	}
	for _, opt := range q.Options {
		if !containsRomaji(pool, opt) {
			t.Fatalf("option %q is not a known seion romaji", opt)
		}
	}
	if romajiFor(pool, domain.ModeHiragana, q.Glyph) != q.Romaji {
		t.Fatalf("romaji %q does not match glyph %q", q.Romaji, q.Glyph)
	}
}

func TestGenerateListeningQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All, testutil.KanaAudio())
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionListening, seionPool)

	if q.Direction != domain.DirectionListening {
		t.Fatalf("Direction = %q, want listening", q.Direction)
	}
	if q.Prompt != "" {
		t.Errorf("Prompt = %q, want empty (the clip is the prompt)", q.Prompt)
	}
	if q.Answer != q.Glyph {
		t.Errorf("Answer = %q, want the glyph %q", q.Answer, q.Glyph)
	}
	if q.Audio == "" {
		t.Error("Audio is empty, want the kana clip")
	}
	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("correct answer %q missing from options %v", q.Answer, q.Options)
	}
	for _, opt := range q.Options {
		if !containsHiragana(filterPool(domain.All, seionPool), opt) {
			t.Fatalf("option %q is not a known seion hiragana", opt)
		}
	}
}

func TestGenerateWritingQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All, testutil.KanaAudio())
	q := quiz.Generate(domain.ModeKatakana, domain.DirectionWriting, seionPool)

	if q.Direction != domain.DirectionWriting {
		t.Fatalf("Direction = %q, want writing", q.Direction)
	}
	if q.Prompt != q.Romaji || q.Answer != q.Glyph {
		t.Errorf("Prompt/Answer = %q/%q, want romaji %q and glyph %q", q.Prompt, q.Answer, q.Romaji, q.Glyph)
	}
	if romajiFor(filterPool(domain.All, seionPool), domain.ModeKatakana, q.Glyph) != q.Romaji {
		t.Errorf("glyph %q is not the katakana for %q", q.Glyph, q.Romaji)
	}
	if len(q.Options) != 0 {
		t.Errorf("Options = %v, want none: the learner draws the answer", q.Options)
	}
	if q.Audio == "" {
		t.Error("Audio is empty, want the kana clip")
	}
}

func TestGenerateReverseKatakana(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeKatakana, domain.DirectionReverse, seionPool)

	if q.Mode != domain.ModeKatakana {
		t.Fatalf("Mode = %q, want katakana", q.Mode)
	}
	pool := filterPool(domain.All, seionPool)
	if !containsKatakana(pool, q.Prompt) {
		t.Fatalf("prompt %q is not a known seion katakana", q.Prompt)
	}
	for _, opt := range q.Options {
		if !containsRomaji(pool, opt) {
			t.Fatalf("option %q is not a known seion romaji", opt)
		}
	}
}

// Yoon glyphs run three chars (きゃ), so filtering and rendering need their
// own check for the contracted set.
func TestGenerateYoonQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, domain.SetYoon)

	if q.Set != domain.SetYoon {
		t.Fatalf("Set = %q, want yoon", q.Set)
	}
	pool := filterPool(domain.All, domain.SetYoon)
	if !containsHiragana(pool, q.Answer) {
		t.Fatalf("answer %q is not a known yoon hiragana", q.Answer)
	}
	for _, opt := range q.Options {
		if !containsHiragana(pool, opt) {
			t.Fatalf("option %q is not a known yoon hiragana", opt)
		}
	}
}

// Dakuon set includes both dakuon and handakuon rows.
func TestGenerateDakuonQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, domain.SetDakuon)

	pool := filterPool(domain.All, domain.SetDakuon)
	if !containsHiragana(pool, q.Answer) {
		t.Fatalf("answer %q is not a known dakuon/handakuon hiragana", q.Answer)
	}
	for _, opt := range q.Options {
		if !containsHiragana(pool, opt) {
			t.Fatalf("option %q is not a known dakuon/handakuon hiragana", opt)
		}
	}
}

func TestGenerateAllQuestion(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, domain.SetAll)
	if q.Set != domain.SetAll {
		t.Fatalf("Set = %q, want all", q.Set)
	}
	if !containsHiragana(domain.All, q.Answer) {
		t.Fatalf("answer %q is not a known hiragana", q.Answer)
	}
	if hasDuplicates(q.Options) {
		t.Fatalf("options contain duplicates: %v", q.Options)
	}
}

// Loanword sounds are katakana only: hiragana questions in any direction can
// neither ask nor offer one, and the loanword set always practises katakana.
func TestGenerateLoanwordSoundsUseKatakana(t *testing.T) {
	loanword := domain.Gaikoku[0].ItemKey()
	directions := []domain.Direction{domain.DirectionForward, domain.DirectionReverse, domain.DirectionListening, domain.DirectionWriting}
	tests := []struct {
		name     string
		mode     domain.Mode
		set      domain.KanaSet
		wantOK   bool
		wantMode domain.Mode
	}{
		{"hiragana all", domain.ModeHiragana, domain.SetAll, false, ""},
		{"hiragana loanword set", domain.ModeHiragana, domain.SetGaikoku, true, domain.ModeKatakana},
		{"katakana all", domain.ModeKatakana, domain.SetAll, true, domain.ModeKatakana},
		{"katakana loanword set", domain.ModeKatakana, domain.SetGaikoku, true, domain.ModeKatakana},
	}
	quiz := NewQuiz(domain.All)
	for _, tt := range tests {
		for _, direction := range directions {
			t.Run(tt.name+" "+string(direction), func(t *testing.T) {
				q, ok, err := quiz.GeneratePlanned(tt.mode, direction, tt.set, Focus[domain.Kana](loanword))
				if err != nil || ok != tt.wantOK {
					t.Fatalf("ok = %v, err = %v, want ok %v", ok, err, tt.wantOK)
				}
				if ok && q.Mode != tt.wantMode {
					t.Errorf("Mode = %q, want %q", q.Mode, tt.wantMode)
				}
			})
		}
	}
}

func TestEligibleKeepsHiraganaFreeOfLoanwordSounds(t *testing.T) {
	quiz := NewQuiz(domain.All)
	for _, set := range []domain.KanaSet{domain.SetSeion, domain.SetDakuon, domain.SetYoon, domain.SetAll} {
		for _, k := range quiz.eligible(domain.ModeHiragana, set) {
			if k.Kind == domain.KindGaikoku {
				t.Errorf("hiragana %s pool holds loanword sound %s", set, k.Katakana)
			}
		}
	}
}

// What a mode can ask stays inside the set's curriculum, and katakana asks all of it.
func TestEligibleStaysInsidePoolKeys(t *testing.T) {
	quiz := NewQuiz(domain.All)
	for _, set := range []domain.KanaSet{domain.SetSeion, domain.SetDakuon, domain.SetYoon, domain.SetGaikoku, domain.SetAll} {
		curriculum := quiz.PoolKeys(set)
		for _, mode := range []domain.Mode{domain.ModeHiragana, domain.ModeKatakana} {
			mode = set.PracticeMode(mode)
			var keys []string
			for _, k := range quiz.eligible(mode, set) {
				keys = append(keys, k.ItemKey())
				if !slices.Contains(curriculum, k.ItemKey()) {
					t.Errorf("%s %s asks %s outside PoolKeys", mode, set, k.ItemKey())
				}
			}
			if mode == domain.ModeKatakana && !slices.Equal(keys, curriculum) {
				t.Errorf("katakana %s asks %d of %d curriculum kana", set, len(keys), len(curriculum))
			}
		}
	}
}

// A table that cannot fill four hiragana choices is refused up front, so no
// question has to borrow a katakana-only sound or run short of options.
func TestNewQuizRequiresFourHiraganaKana(t *testing.T) {
	tests := []struct {
		name      string
		kanas     []domain.Kana
		wantPanic bool
	}{
		{"two loanword sounds make up the four", []domain.Kana{domain.All[0], domain.All[1], domain.Gaikoku[0], domain.Gaikoku[1]}, true},
		{"four hiragana kana", []domain.Kana{domain.All[0], domain.All[1], domain.All[2], domain.All[3], domain.Gaikoku[0]}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if got := recover() != nil; got != tt.wantPanic {
					t.Errorf("panicked = %v, want %v", got, tt.wantPanic)
				}
			}()
			NewQuiz(tt.kanas)
		})
	}
}

// The smallest accepted table still yields four distinct choices in every mode,
// set and direction, widening instead of panicking when a set runs short.
func TestGenerateSmallTableNeverRunsShort(t *testing.T) {
	kanas := []domain.Kana{domain.All[0], domain.All[1], domain.All[2], domain.All[3], domain.Gaikoku[0], domain.Gaikoku[1]}
	quiz := NewQuiz(kanas)
	for _, mode := range []domain.Mode{domain.ModeHiragana, domain.ModeKatakana} {
		for _, set := range []domain.KanaSet{domain.SetSeion, domain.SetDakuon, domain.SetGaikoku, domain.SetAll} {
			for _, direction := range []domain.Direction{domain.DirectionForward, domain.DirectionReverse, domain.DirectionListening} {
				q := quiz.Generate(mode, direction, set)
				if len(q.Options) != 4 {
					t.Errorf("%s %s %s: %d options, want 4", mode, set, direction, len(q.Options))
				}
				if q.Mode == domain.ModeHiragana {
					for _, option := range q.Options {
						if domain.IsLoanwordKey(option) {
							t.Errorf("%s %s %s offers loanword sound %s", mode, set, direction, option)
						}
					}
				}
			}
		}
	}
}

func TestGenerateInvalidModeFallsBack(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.Mode("garbage"), domain.DirectionForward, seionPool)
	if q.Mode != domain.ModeHiragana {
		t.Fatalf("invalid mode should fall back to hiragana, got %q", q.Mode)
	}
}

func TestGenerateInvalidDirectionFallsBack(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.Direction("garbage"), seionPool)
	if q.Direction != domain.DirectionForward {
		t.Fatalf("invalid direction should fall back to forward, got %q", q.Direction)
	}
}

func TestGenerateInvalidSetFallsBackToAll(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, domain.KanaSet("garbage"))
	if q.Set != domain.SetAll {
		t.Fatalf("invalid set should fall back to all, got %q", q.Set)
	}
}

func TestGenerateKatakanaUsesKatakanaGlyphs(t *testing.T) {
	quiz := NewQuiz(domain.All)
	q := quiz.Generate(domain.ModeKatakana, domain.DirectionForward, seionPool)
	pool := filterPool(domain.All, seionPool)
	for _, opt := range q.Options {
		if !containsKatakana(pool, opt) {
			t.Fatalf("option %q is not a known seion katakana", opt)
		}
	}
}

func TestGenerateHonorsPickerForcedIndex(t *testing.T) {
	quiz := NewQuiz(domain.All)
	pool := filterPool(domain.All, seionPool)
	want := pool[3]
	pick := func(p []domain.Kana) (int, error) {
		for i, k := range p {
			if k.Hiragana == want.Hiragana {
				return i, nil
			}
		}
		return -1, nil
	}

	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, seionPool, pick)
	if q.Answer != want.Hiragana {
		t.Fatalf("Answer = %q, want forced pick %q", q.Answer, want.Hiragana)
	}
	if !slices.Contains(q.Options, want.Hiragana) {
		t.Fatalf("Options %v missing forced pick %q", q.Options, want.Hiragana)
	}
}

func TestGenerateWithPickerOutOfRangeFallsBackToRandom(t *testing.T) {
	quiz := NewQuiz(domain.All)
	pick := func([]domain.Kana) (int, error) { return -1, nil }
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, seionPool, pick)
	if len(q.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(q.Options))
	}
	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("correct answer %q missing from options %v", q.Answer, q.Options)
	}
}

func TestGenerateNilPickerVariadicUnaffected(t *testing.T) {
	quiz := NewQuiz(domain.All)
	var nilPick PickFunc[domain.Kana]
	q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, seionPool, nilPick)
	if !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("correct answer %q missing from options %v", q.Answer, q.Options)
	}
}

// Statistical by design: the cap leaves one distractor plain-random, so 70%
// sits well above unbiased draws (~10%) while still catching a lost bias.
func TestGenerateConfusableDistractorsCoOccur(t *testing.T) {
	quiz := NewQuiz(domain.All)
	pool := filterPool(domain.All, seionPool)

	var withConfusableAnswer, withConfusableDistractor int
	for range 500 {
		q := quiz.Generate(domain.ModeHiragana, domain.DirectionForward, seionPool)
		confusable := domain.ConfusableRomaji(domain.ModeHiragana, q.Romaji)
		if len(confusable) == 0 {
			continue
		}
		withConfusableAnswer++

		confusableSet := make(map[string]struct{}, len(confusable))
		for _, r := range confusable {
			confusableSet[r] = struct{}{}
		}
		for _, opt := range q.Options {
			if opt == q.Answer {
				continue
			}
			if _, ok := confusableSet[romajiFor(pool, domain.ModeHiragana, opt)]; ok {
				withConfusableDistractor++
				break
			}
		}
	}

	if withConfusableAnswer == 0 {
		t.Fatal("no draw in 500 attempts produced an answer with a modeled confusable group — table or pool mismatch")
	}
	if pct := float64(withConfusableDistractor) / float64(withConfusableAnswer) * 100; pct < 70 {
		t.Fatalf("only %.1f%% of %d confusable-answer draws had a same-group distractor, want >= 70%%", pct, withConfusableAnswer)
	}
}

// Confusability belongs to the kana pair, so reverse questions reuse the
// forward tables unchanged.
func TestGenerateReverseConfusableDistractorsCoOccur(t *testing.T) {
	quiz := NewQuiz(domain.All)

	var withConfusableAnswer, withConfusableDistractor int
	for range 500 {
		q := quiz.Generate(domain.ModeHiragana, domain.DirectionReverse, seionPool)
		confusable := domain.ConfusableRomaji(domain.ModeHiragana, q.Answer)
		if len(confusable) == 0 {
			continue
		}
		withConfusableAnswer++

		confusableSet := make(map[string]struct{}, len(confusable))
		for _, r := range confusable {
			confusableSet[r] = struct{}{}
		}
		for _, opt := range q.Options {
			if opt == q.Answer {
				continue
			}
			if _, ok := confusableSet[opt]; ok {
				withConfusableDistractor++
				break
			}
		}
	}

	if withConfusableAnswer == 0 {
		t.Fatal("no draw in 500 attempts produced an answer with a modeled confusable group — table or pool mismatch")
	}
	if pct := float64(withConfusableDistractor) / float64(withConfusableAnswer) * 100; pct < 70 {
		t.Fatalf("only %.1f%% of %d confusable-answer draws had a same-group distractor, want >= 70%%", pct, withConfusableAnswer)
	}
}

func TestPickNBiasedEmptySimilarNeverPanics(t *testing.T) {
	got := pickNBiased(6, 4, 0, nil, maxSimilarDistractors)
	if len(got) != 4 {
		t.Fatalf("got %d indices, want 4", len(got))
	}
	if hasDuplicateInts(got) {
		t.Fatalf("indices contain duplicates: %v", got)
	}
	if got[0] != 0 {
		t.Fatalf("index 0 = %d, want the resolved correct index 0", got[0])
	}
}

func TestPickNBiasedSingleSimilarItem(t *testing.T) {
	got := pickNBiased(6, 4, 0, []int{3}, maxSimilarDistractors)
	if len(got) != 4 {
		t.Fatalf("got %d indices, want 4", len(got))
	}
	if hasDuplicateInts(got) {
		t.Fatalf("indices contain duplicates: %v", got)
	}
	if !slices.Contains(got, 3) {
		t.Fatalf("got %v, want the lone similar candidate 3 to be included", got)
	}
}

func TestPickNBiasedRespectsMaxSimilarCap(t *testing.T) {
	similar := []int{1, 2, 3, 4, 5}
	got := pickNBiased(10, 4, 0, similar, maxSimilarDistractors)
	if len(got) != 4 {
		t.Fatalf("got %d indices, want 4", len(got))
	}
	if hasDuplicateInts(got) {
		t.Fatalf("indices contain duplicates: %v", got)
	}
	fromSimilar := 0
	for _, idx := range got[1:] {
		if slices.Contains(similar, idx) {
			fromSimilar++
		}
	}
	if fromSimilar != maxSimilarDistractors {
		t.Fatalf("got %d distractors from the similar pool, want exactly maxSimilarDistractors=%d (pool has %d candidates available)", fromSimilar, maxSimilarDistractors, len(similar))
	}
}

func TestPickNBiasedForcedCorrectHonored(t *testing.T) {
	got := pickNBiased(8, 4, 5, []int{1, 2}, maxSimilarDistractors)
	if got[0] != 5 {
		t.Fatalf("got[0] = %d, want forced correct index 5", got[0])
	}
	if hasDuplicateInts(got) {
		t.Fatalf("indices contain duplicates: %v", got)
	}
}

func TestResolveCorrect(t *testing.T) {
	if got := resolveCorrect(10, 3); got != 3 {
		t.Fatalf("resolveCorrect(10, 3) = %d, want 3", got)
	}
	for _, forced := range []int{-1, 10, 100} {
		got := resolveCorrect(10, forced)
		if got < 0 || got >= 10 {
			t.Fatalf("resolveCorrect(10, %d) = %d, want a value in [0,10)", forced, got)
		}
	}
}

func TestConfusableIndicesExcludesCorrect(t *testing.T) {
	pool := filterPool(domain.All, seionPool)
	for i, k := range pool {
		if len(domain.ConfusableRomaji(domain.ModeHiragana, k.Romaji)) == 0 {
			continue
		}
		got := confusableIndices(pool, domain.ModeHiragana, i)
		if slices.Contains(got, i) {
			t.Fatalf("confusableIndices for %q includes its own index %d", k.Hiragana, i)
		}
	}
}

func TestQuizPanicsOnTinyTable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic with fewer than four kana")
		}
	}()
	_ = NewQuiz(domain.Gojuon[:2])
}

func filterPool(all []domain.Kana, set domain.KanaSet) []domain.Kana {
	out := make([]domain.Kana, 0, len(all))
	for _, k := range all {
		if set.Matches(k.Kind) {
			out = append(out, k)
		}
	}
	return out
}

func containsHiragana(kanas []domain.Kana, s string) bool {
	for _, k := range kanas {
		if k.Hiragana == s {
			return true
		}
	}
	return false
}

func containsKatakana(kanas []domain.Kana, s string) bool {
	for _, k := range kanas {
		if k.Katakana == s {
			return true
		}
	}
	return false
}

func containsRomaji(kanas []domain.Kana, s string) bool {
	for _, k := range kanas {
		if k.Romaji == s {
			return true
		}
	}
	return false
}

func romajiFor(kanas []domain.Kana, m domain.Mode, glyph string) string {
	for _, k := range kanas {
		if k.Char(m) == glyph {
			return k.Romaji
		}
	}
	return ""
}

func hasDuplicates(s []string) bool {
	seen := make(map[string]struct{}, len(s))
	for _, v := range s {
		if _, ok := seen[v]; ok {
			return true
		}
		seen[v] = struct{}{}
	}
	return false
}

func hasDuplicateInts(s []int) bool {
	seen := make(map[int]struct{}, len(s))
	for _, v := range s {
		if _, ok := seen[v]; ok {
			return true
		}
		seen[v] = struct{}{}
	}
	return false
}
