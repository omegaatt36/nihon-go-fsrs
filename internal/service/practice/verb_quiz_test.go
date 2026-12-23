package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Small fixed table spanning every VerbClass across both JLPT sets, so
// set-filtered and all-pool paths each clear the four-entry minimum.
var verbPool = []domain.Word{
	{Kanji: "書く", Kana: "かく", Romaji: "kaku", Simple: "to write", Level: domain.LevelN5},
	{Kanji: "話す", Kana: "はなす", Romaji: "hanasu", Simple: "to talk", Level: domain.LevelN5},
	{Kanji: "読む", Kana: "よむ", Romaji: "yomu", Simple: "to read", Level: domain.LevelN5},
	{Kanji: "食べる", Kana: "たべる", Romaji: "taberu", Simple: "to eat", Level: domain.LevelN5},
	{Kanji: "見る", Kana: "みる", Romaji: "miru", Simple: "to see", Level: domain.LevelN4},
	{Kanji: "する", Kana: "する", Romaji: "suru", Simple: "to do", Level: domain.LevelN4},
	{Kanji: "来る", Kana: "くる", Romaji: "kuru", Simple: "to come", Level: domain.LevelN4},
	{Kanji: "帰る", Kana: "かえる", Romaji: "kaeru", Simple: "to return home", Level: domain.LevelN4},
}

func TestVerbQuizGenerateBasics(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	for _, form := range domain.VerbForms {
		t.Run(string(form), func(t *testing.T) {
			got := q.Generate(form, domain.SetAllWords)
			if got.Form != form {
				t.Fatalf("Form = %q, want %q", got.Form, form)
			}
			if len(got.Options) != 4 {
				t.Fatalf("Options has %d entries, want 4", len(got.Options))
			}
			if hasDuplicates(got.Options) {
				t.Fatalf("options contain duplicates: %v", got.Options)
			}
			if !slices.Contains(got.Options, got.Answer) {
				t.Fatalf("answer %q missing from options %v", got.Answer, got.Options)
			}
			if got.Prompt == got.Answer {
				t.Fatalf("prompt %q must not equal answer %q", got.Prompt, got.Answer)
			}
			wantAnswer := domain.Conjugate(got.Word.Kanji, got.Word.Kana, got.Class, form)
			if got.Answer != wantAnswer {
				t.Fatalf("Answer = %q, want Conjugate(...) = %q", got.Answer, wantAnswer)
			}
		})
	}
}

func TestVerbQuizInvalidFormFallsBackToMasu(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	got := q.Generate(domain.VerbForm("garbage"), domain.SetAllWords)
	if got.Form != domain.FormMasu {
		t.Fatalf("invalid form should fall back to masu, got %q", got.Form)
	}
}

func TestVerbQuizInvalidSetFallsBackToAll(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	got := q.Generate(domain.FormMasu, domain.WordSet("garbage"))
	if got.Set != domain.SetAllWords {
		t.Fatalf("invalid set should fall back to all, got %q", got.Set)
	}
}

func TestVerbQuizSetFilters(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	got := q.Generate(domain.FormMasu, domain.SetN5)
	if got.Set != domain.SetN5 {
		t.Fatalf("Set = %q, want n5", got.Set)
	}
	if got.Word.Level != domain.LevelN5 {
		t.Fatalf("Word.Level = %q, want N5 (SetN5 should only draw N5 verbs)", got.Word.Level)
	}
}

func TestVerbQuizPanicsWhenNoVerbsFound(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic when the word table has no IsVerb-accepted entries")
		}
	}()
	nonVerbs := []domain.Word{
		{Kanji: "水", Kana: "みず", Simple: "water", Level: domain.LevelN5},
		{Kanji: "火", Kana: "ひ", Simple: "fire", Level: domain.LevelN5},
		{Kanji: "木", Kana: "き", Simple: "tree", Level: domain.LevelN5},
	}
	_ = NewVerbQuiz(nonVerbs)
}

func TestVerbQuizKeepsSmallRequestedSet(t *testing.T) {
	// Choices no longer require other verbs, so a one-verb set stays filtered.
	tiny := []domain.Word{
		{Kanji: "書く", Kana: "かく", Simple: "to write", Level: domain.LevelN5},
		{Kanji: "話す", Kana: "はなす", Simple: "to talk", Level: domain.LevelN5},
		{Kanji: "読む", Kana: "よむ", Simple: "to read", Level: domain.LevelN5},
		{Kanji: "見る", Kana: "みる", Simple: "to see", Level: domain.LevelN4},
	}
	q := NewVerbQuiz(tiny)
	got := q.Generate(domain.FormMasu, domain.SetN4)
	if got.Word.Level != domain.LevelN4 {
		t.Fatalf("Word.Level = %q, want N4", got.Word.Level)
	}
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if hasDuplicates(got.Options) {
		t.Fatalf("options contain duplicates: %v", got.Options)
	}
}

func TestVerbQuizGenerateHonorsPickerForcedIndex(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	want := verbPool[3]
	pick := func(pool []domain.Word) (int, error) {
		for i, w := range pool {
			if w.Kanji == want.Kanji {
				return i, nil
			}
		}
		return -1, nil
	}
	got := q.Generate(domain.FormTe, domain.SetAllWords, pick)
	if got.Word.Kanji != want.Kanji {
		t.Fatalf("Word.Kanji = %q, want forced pick %q", got.Word.Kanji, want.Kanji)
	}
	if got.Answer != "たべて" {
		t.Fatalf("Answer = %q, want たべて (食べる's te form)", got.Answer)
	}
}

func TestVerbQuizGenerateWithPickerOutOfRangeFallsBackToRandom(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	pick := func([]domain.Word) (int, error) { return -1, nil }
	got := q.Generate(domain.FormMasu, domain.SetAllWords, pick)
	if len(got.Options) != 4 {
		t.Fatalf("Options has %d entries, want 4", len(got.Options))
	}
	if !slices.Contains(got.Options, got.Answer) {
		t.Fatalf("correct answer %q missing from options %v", got.Answer, got.Options)
	}
}

// The result needs Word and Class to render the dictionary entry and
// the 五段/一段/不規則 label.
func TestVerbQuizCarriesWordAndClassForRender(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	got := q.Generate(domain.FormMasu, domain.SetAllWords)
	if got.Word.Kanji == "" || got.Word.Kana == "" {
		t.Fatal("Word field should be populated")
	}
	wantClass := domain.Classify(got.Word.Kanji, got.Word.Kana)
	if got.Class != wantClass {
		t.Fatalf("Class = %v, want %v (Classify(%q, %q))", got.Class, wantClass, got.Word.Kanji, got.Word.Kana)
	}
}

func TestVerbQuizGenerateWithThinSimilarPoolNeverPanics(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "書く", Kana: "かく", Simple: "to write", Level: domain.LevelN5},
		{Kanji: "話す", Kana: "はなす", Simple: "to talk", Level: domain.LevelN5},
		{Kanji: "食べる", Kana: "たべる", Simple: "to eat", Level: domain.LevelN5},
		{Kanji: "する", Kana: "する", Simple: "to do", Level: domain.LevelN5},
	}
	q := NewVerbQuiz(pool)
	for range 50 {
		got := q.Generate(domain.FormNai, domain.SetAllWords)
		if len(got.Options) != 4 {
			t.Fatalf("Options has %d entries, want 4", len(got.Options))
		}
		if hasDuplicates(got.Options) {
			t.Fatalf("options contain duplicates: %v", got.Options)
		}
	}
}

func TestVerbQuizEveryVerbAndFormHasOneAnswer(t *testing.T) {
	q := NewVerbQuiz(testutil.Words())
	for _, form := range domain.VerbForms {
		for idx, w := range verbsWithForm(q.verbs, form) {
			got := q.Generate(form, domain.SetAllWords, func([]domain.Word) (int, error) { return idx, nil })
			if got.Word.ItemKey() != w.ItemKey() {
				t.Fatalf("forced %q, got %q", w.ItemKey(), got.Word.ItemKey())
			}
			if got.Prompt == got.Answer {
				t.Fatalf("%s/%s: Prompt == Answer == %q", w.ItemKey(), form, got.Answer)
			}
			if len(got.Options) != 4 || hasDuplicates(got.Options) {
				t.Fatalf("%s/%s: invalid options %v", w.ItemKey(), form, got.Options)
			}
			rebuilt, ok := q.Answer(w.ItemKey(), form)
			if !ok || rebuilt.Answer != got.Answer {
				t.Fatalf("%s/%s: answer reconstruction differs: %+v", w.ItemKey(), form, rebuilt)
			}
			count := 0
			for _, option := range got.Options {
				if option == rebuilt.Answer {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("%s/%s: %d correct options in %v", w.ItemKey(), form, count, got.Options)
			}
		}
	}
}

func TestVerbQuizUsesSameVerbDistractors(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	cases := []struct {
		form    domain.VerbForm
		allowed []string
	}{
		{domain.FormMasu, []string{"かきます", "かます", "かくます", "かかます", "かります", "かいます"}},
		{domain.FormTe, []string{"かいて", "かて", "かって", "かんで", "かいで", "かして", "かきて", "かくて"}},
		{domain.FormTa, []string{"かいた", "かた", "かった", "かんだ", "かいだ", "かした", "かきた", "かくた"}},
		{domain.FormNai, []string{"かかない", "かない", "かきない", "かくない", "からない", "かわない", "かさない"}},
		{domain.FormPotential, []string{"かける", "かられる", "かかれる", "かくれる", "かけれる"}},
		{domain.FormVolitional, []string{"かこう", "かよう", "かくよう", "かかう", "かけよう"}},
		{domain.FormConditional, []string{"かけば", "かれば", "かくば", "かかば", "かくれば"}},
		{domain.FormPassive, []string{"かかれる", "かられる", "かける", "かくれる", "かかられる"}},
		{domain.FormCausative, []string{"かかせる", "かさせる", "かくせる", "かかさせる", "かけさせる"}},
	}
	for _, tc := range cases {
		t.Run(string(tc.form), func(t *testing.T) {
			for range 20 {
				got := q.Generate(tc.form, domain.SetAllWords, func([]domain.Word) (int, error) { return 0, nil })
				for _, opt := range got.Options {
					if !slices.Contains(tc.allowed, opt) {
						t.Fatalf("%q is not a conjugation attempt of 書く: %v", opt, got.Options)
					}
				}
			}
		})
	}
}

func TestVerbQuizAcceptsSingleVerbPool(t *testing.T) {
	q := NewVerbQuiz(verbPool[:1])
	got := q.Generate(domain.FormTe, domain.SetAllWords)
	if got.Word.ItemKey() != verbPool[0].ItemKey() || len(got.Options) != 4 || hasDuplicates(got.Options) {
		t.Fatalf("invalid single-verb question: %+v", got)
	}
}

func TestVerbQuizDoesNotOfferTouAlternateAsWrong(t *testing.T) {
	q := NewVerbQuiz([]domain.Word{{Kanji: "問う", Kana: "とう", Simple: "[他動1]詢問"}})
	for _, tc := range []struct {
		form      domain.VerbForm
		alternate string
	}{
		{domain.FormTe, "とって"}, {domain.FormTa, "とった"},
	} {
		for range 30 {
			got := q.Generate(tc.form, domain.SetAllWords)
			if slices.Contains(got.Options, tc.alternate) {
				t.Fatalf("valid alternate %q offered as wrong: %v", tc.alternate, got.Options)
			}
		}
	}
}

// ら抜き 食べれる and 来れる are common speech, so marking them wrong would teach a falsehood.
func TestVerbQuizNeverOffersRaNukiAsWrong(t *testing.T) {
	q := NewVerbQuiz(verbPool)
	for _, tc := range []struct{ key, raNuki string }{
		{"食べる\tたべる", "たべれる"},
		{"見る\tみる", "みれる"},
		{"来る\tくる", "これる"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for range 50 {
				got := q.Generate(domain.FormPotential, domain.SetAllWords, Focus[domain.Word](tc.key))
				if got.Word.ItemKey() != tc.key {
					t.Fatalf("focused %q, got %q", tc.key, got.Word.ItemKey())
				}
				if slices.Contains(got.Options, tc.raNuki) {
					t.Fatalf("options %v include ら抜き %q", got.Options, tc.raNuki)
				}
			}
		})
	}
}

func TestVerbQuizSkipsVerbsWithoutTheForm(t *testing.T) {
	pool := append([]domain.Word{{Kanji: "ある", Kana: "ある", Simple: "to be", Level: domain.LevelN5}}, verbPool...)
	q := NewVerbQuiz(pool)
	for range 200 {
		if got := q.Generate(domain.FormPotential, domain.SetAllWords); got.Word.Kana == "ある" {
			t.Fatalf("drew ある for 可能形: %+v", got)
		}
	}
	if _, ok := q.Answer("ある\tある", domain.FormPotential); ok {
		t.Fatal("Answer accepted ある for 可能形")
	}
	if _, ok, err := q.GeneratePlanned(domain.FormPotential, domain.SetAllWords, Focus[domain.Word]("ある\tある")); ok || err != nil {
		t.Fatal("GeneratePlanned served ある for 可能形")
	}
	if got, ok := q.Answer("ある\tある", domain.FormMasu); !ok || got.Answer != "あります" {
		t.Fatalf("ある still needs ます形, got %+v %v", got, ok)
	}
}

func TestVerbQuizReturnsFalseWhenNoVerbsTakeRequestedForm(t *testing.T) {
	pool := []domain.Word{
		{Kanji: "ある", Kana: "ある", Simple: "to be", Level: domain.LevelN5},
		{Kanji: "分かる", Kana: "わかる", Simple: "to understand", Level: domain.LevelN5},
	}
	q := NewVerbQuiz(pool)
	if _, ok, err := q.GeneratePlanned(domain.FormPotential, domain.SetAllWords, func(p []domain.Word) (int, error) { return 0, nil }); ok || err != nil {
		t.Fatal("expected ok=false when no verb in the catalog takes FormPotential")
	}
	if got := q.Generate(domain.FormPotential, domain.SetAllWords); got.Prompt != "" {
		t.Fatalf("expected empty VerbQuestion, got %+v", got)
	}
}
