package practice

import (
	"maps"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// testMockWords returns synthetic N5 words written wholly in kanji, plus a
// few N4 words the N5 exam must never ask.
func testMockWords() []domain.Word {
	var out []domain.Word
	for i := range 30 {
		kanji := string(rune('一'+2*i)) + string(rune('一'+2*i+1))
		kana := string(rune('か'+i)) + "や"
		out = append(out, domain.Word{Kanji: kanji, Kana: kana, Simple: "詞" + kana, Level: domain.LevelN5})
	}
	for i := range 5 {
		kanji := string(rune('山'+i)) + "川"
		out = append(out, domain.Word{Kanji: kanji, Kana: string(rune('あ'+i)) + "ゆ", Level: domain.LevelN4})
	}
	return out
}

// distinctCloze is testClozeSentences with a different sentence each time,
// since the exam asks a prompt only once.
func distinctCloze() []domain.ClozeSentence {
	out := testClozeSentences()
	for i := range out {
		out[i].Prefix = string(rune('Ａ'+i)) + out[i].Prefix
	}
	return out
}

func distinctParticles() []domain.ParticleSentence {
	out := testParticleSentences()
	for i := range out {
		out[i].Prefix = string(rune('Ａ'+i)) + out[i].Prefix
	}
	return out
}

func sectionCounts(exam MockExam) map[MockSection]int {
	counts := map[MockSection]int{}
	for _, q := range exam.Questions {
		counts[q.Section]++
	}
	return counts
}

func TestMockExamBuild(t *testing.T) {
	words := testMockWords()
	n5 := map[string]bool{}
	for _, w := range words {
		if w.Level == domain.LevelN5 {
			n5[w.ItemKey()] = true
		}
	}

	tests := []struct {
		name      string
		cloze     *ClozeQuiz
		particles *ParticleQuiz
		want      map[MockSection]int
	}{
		{
			name: "words only",
			want: map[MockSection]int{MockKanjiReading: 7, MockOrthography: 5},
		},
		{
			name:      "with sentence tables",
			cloze:     NewClozeQuiz(distinctCloze(), testClozeWords()),
			particles: NewParticleQuiz(distinctParticles(), testParticleWords()),
			// The fixtures hold four N5 sentences each, so those sections stop there.
			want: map[MockSection]int{MockKanjiReading: 7, MockOrthography: 5, MockContext: 4, MockGrammar: 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewMockExamBuilder(NewWordQuiz(words), tt.cloze, tt.particles, nil)
			exam := b.Build(domain.SetN5)
			if exam.Set != domain.SetN5 {
				t.Fatalf("Set = %q, want n5", exam.Set)
			}
			if got := sectionCounts(exam); !maps.Equal(got, tt.want) {
				t.Fatalf("section counts = %v, want %v", got, tt.want)
			}

			order := map[MockSection]int{}
			for i, plan := range MockPlan {
				order[plan.Section] = i
			}
			seenWords := map[string]bool{}
			seenPrompts := map[string]bool{}
			for i, q := range exam.Questions {
				if i > 0 && order[q.Section] < order[exam.Questions[i-1].Section] {
					t.Fatalf("question %d (%s) comes after a later section", i, q.Section)
				}
				if len(q.Options) != optionCount || !slices.Contains(q.Options, q.Answer) {
					t.Fatalf("question %d options %v must be four and contain %q", i, q.Options, q.Answer)
				}
				distinct := slices.Clone(q.Options)
				slices.Sort(distinct)
				if len(slices.Compact(distinct)) != optionCount {
					t.Fatalf("question %d has repeated options %v", i, q.Options)
				}
				if q.Key == "" || q.Kind == "" || q.Direction == "" {
					t.Fatalf("question %d lacks its drill link: %+v", i, q)
				}
				if seenPrompts[string(q.Section)+q.Prompt] {
					t.Fatalf("prompt %q asked twice in %s", q.Prompt, q.Section)
				}
				seenPrompts[string(q.Section)+q.Prompt] = true

				switch q.Section {
				case MockKanjiReading, MockOrthography:
					if !n5[q.Key] {
						t.Fatalf("question %d asks non-N5 word %q", i, q.Key)
					}
					if seenWords[q.Key] {
						t.Fatalf("word %q asked twice", q.Key)
					}
					seenWords[q.Key] = true
				}
				switch q.Section {
				case MockKanjiReading:
					if q.Prompt != q.Word.Kanji || q.Answer != q.Word.Kana {
						t.Fatalf("kanji reading %+v should ask the reading of the spelling", q)
					}
				case MockOrthography:
					if q.Prompt != q.Word.Kana || q.Answer != q.Word.Kanji {
						t.Fatalf("orthography %+v should ask the spelling of the reading", q)
					}
				}
			}
		})
	}
}

func TestMockExamBuildDefaultsSet(t *testing.T) {
	b := NewMockExamBuilder(NewWordQuiz(testMockWords()), nil, nil, nil)
	for _, set := range []domain.WordSet{"", domain.SetAllWords, "bogus"} {
		if got := b.Build(set).Set; got != domain.SetN5 {
			t.Fatalf("Build(%q).Set = %q, want n5", set, got)
		}
	}
}

func TestMockFakeSpellings(t *testing.T) {
	// 校 and 高 share the on reading コウ, so a fake for 学校 should try 学高
	// before a kanji that only appears somewhere in the word table.
	kanji := []domain.Kanji{
		{Char: "学", On: []string{"ガク"}},
		{Char: "校", On: []string{"コウ"}},
		{Char: "高", On: []string{"コウ"}},
		{Char: "交", On: []string{"コウ"}},
		{Char: "考", On: []string{"コウ"}},
		{Char: "港", On: []string{"コウ"}}, // sounds alike but no word here uses it
	}
	words := []domain.Word{
		{Kanji: "学校", Kana: "がっこう", Level: domain.LevelN5},
		{Kanji: "学交", Kana: "がっこう", Level: domain.LevelN5}, // a homophone spelling must never be a distractor
		{Kanji: "大学", Kana: "だいがく", Level: domain.LevelN5},
		{Kanji: "先生", Kana: "せんせい", Level: domain.LevelN5},
	}
	b := NewMockExamBuilder(NewWordQuiz(words), nil, nil, kanji)
	chars := []string{"学", "校", "高", "交", "考", "大", "先", "生", "語"}

	for range 20 {
		fakes := b.fakeSpellings(words[0], chars, []string{"学校", "学交"})
		if len(fakes) != distractorCount {
			t.Fatalf("fakes = %v, want %d", fakes, distractorCount)
		}
		if slices.Contains(fakes, "学校") || slices.Contains(fakes, "学交") {
			t.Fatalf("fakes %v contain a real spelling of がっこう", fakes)
		}
		for _, f := range fakes[:2] {
			if f != "学高" && f != "学考" {
				t.Fatalf("fakes %v should start with the sound-alike swaps", fakes)
			}
		}
		if slices.Contains(fakes, "学港") {
			t.Fatalf("fakes %v use a kanji no word at this level has", fakes)
		}
	}
}

// The app must give a usable exam with no data pack: the built-in words and
// kanji fill both vocabulary sections.
func TestMockExamWithBuiltInData(t *testing.T) {
	b := NewMockExamBuilder(NewWordQuiz(domain.StarterWords), nil, nil, domain.StarterKanji)
	for range 20 {
		got := sectionCounts(b.Build(domain.SetN5))
		want := map[MockSection]int{MockKanjiReading: 7, MockOrthography: 5}
		if !maps.Equal(got, want) {
			t.Fatalf("section counts = %v, want %v", got, want)
		}
	}
}

func TestMockExamNilWordsAndStemOnlyEligibility(t *testing.T) {
	empty := NewMockExamBuilder(nil, nil, nil, nil).Build(domain.SetN5)
	if len(empty.Questions) != 0 {
		t.Fatalf("nil words produced %d questions, want 0", len(empty.Questions))
	}

	words := []domain.Word{
		{Kanji: "高い", Kana: "たかい", Level: domain.LevelN5},
		{Kanji: "山川", Kana: "やま", Level: domain.LevelN5},
		{Kanji: "木火", Kana: "きか", Level: domain.LevelN5},
		{Kanji: "水土", Kana: "みず", Level: domain.LevelN5},
		{Kanji: "金石", Kana: "かね", Level: domain.LevelN5},
	}
	b := NewMockExamBuilder(NewWordQuiz(words), nil, nil, nil)
	exam := b.Build(domain.SetN5)
	var orthographyKeys []string
	for _, q := range exam.Questions {
		if q.Section == MockKanjiReading && q.Key == "高い\tたかい" {
			t.Fatal("stem-only word appeared in kanji_reading")
		}
		if q.Section == MockOrthography {
			orthographyKeys = append(orthographyKeys, q.Key)
		}
	}
	if !slices.Contains(orthographyKeys, "高い\tたかい") {
		t.Fatalf("stem-only word skipped by kanji_reading was excluded from orthography: %v", orthographyKeys)
	}
}
