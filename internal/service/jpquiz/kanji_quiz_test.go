package jpquiz

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func kanjiFixture() []domain.Kanji {
	return []domain.Kanji{
		{Char: "日", On: []string{"ニチ", "ジツ"}, Kun: []string{"ひ", "-か"}, Strokes: 4, Level: domain.LevelN5},
		{Char: "火", On: []string{"カ"}, Kun: []string{"ひ"}, Strokes: 4, Level: domain.LevelN5},
		{Char: "食", On: []string{"ショク"}, Kun: []string{"た.べる", "く.う"}, Strokes: 9, Level: domain.LevelN5},
		{Char: "山", On: []string{"サン"}, Kun: []string{"やま"}, Strokes: 3, Level: domain.LevelN5},
		{Char: "川", On: []string{"セン"}, Kun: []string{"かわ"}, Strokes: 3, Level: domain.LevelN5},
		{Char: "海", On: []string{"カイ"}, Kun: []string{"うみ"}, Strokes: 9, Level: domain.LevelN4},
		{Char: "々", Strokes: 3},
		{Char: "日本", On: []string{"ニホン"}},
	}
}

func TestNewKanjiQuizFiltersAndNeedsFour(t *testing.T) {
	q := NewKanjiQuiz(kanjiFixture())
	if q == nil {
		t.Fatal("NewKanjiQuiz = nil, want a quiz")
	}
	if _, ok := q.Find("々"); ok {
		t.Error("a kanji without readings should be dropped")
	}
	if _, ok := q.Find("日本"); ok {
		t.Error("a multi-character entry should be dropped")
	}
	if got, want := q.PoolKeys(domain.SetN5), []string{"日", "火", "食", "山", "川"}; !slices.Equal(got, want) {
		t.Errorf("N5 pool = %v, want %v", got, want)
	}
	if got := len(q.Pool(domain.SetAllWords)); got != 6 {
		t.Errorf("all pool = %d, want 6", got)
	}
	if NewKanjiQuiz(kanjiFixture()[:3]) != nil {
		t.Error("three kanji cannot make a four-choice question")
	}
}

func TestKanjiQuizGenerate(t *testing.T) {
	q := NewKanjiQuiz(kanjiFixture())
	for range 50 {
		read, ok, err := q.Generate(domain.KanjiRead, domain.SetN5, practice.Focus[domain.Kanji]("日"))
		if err != nil || !ok || read.Prompt != "日" || len(read.Options) != 4 {
			t.Fatalf("read question = %+v, %v", read, ok)
		}
		if read.Answer != "ニチ" && read.Answer != "ひ" {
			t.Errorf("read answer %q, want a primary reading", read.Answer)
		}
		if !slices.Contains(read.Options, read.Answer) || !slices.Contains(read.Accepted, "か") {
			t.Errorf("read question %+v should offer the answer and accept every reading", read)
		}
		for _, o := range read.Options {
			if o != read.Answer && domain.KanjiReadingSound(o) == "ひ" {
				t.Errorf("distractor %q sounds like a reading of 日", o)
			}
		}
	}

	pick, ok, err := q.Generate(domain.KanjiPick, domain.SetN5, practice.Focus[domain.Kanji]("食"))
	if err != nil || !ok || pick.Answer != "食" || pick.Prompt != "ショク・た（べる）" || len(pick.Options) != 4 || !slices.Contains(pick.Options, "食") {
		t.Errorf("pick question = %+v", pick)
	}
	write, ok, err := q.Generate(domain.KanjiWrite, domain.SetN5, practice.Focus[domain.Kanji]("山"))
	if err != nil || !ok || write.Answer != "山" || len(write.Options) != 0 || !slices.Equal(write.Accepted, []string{"山"}) {
		t.Errorf("write question = %+v", write)
	}

	if _, ok, err := q.Generate(domain.KanjiRead, domain.SetN5, practice.Focus[domain.Kanji]("海")); ok || err != nil {
		t.Error("an N4 kanji should not be asked from the N5 pool")
	}
	if got, ok, err := q.Generate("bogus", "bogus", practice.Focus[domain.Kanji]("海")); err != nil || !ok || got.Direction != domain.KanjiRead || got.Set != domain.SetAllWords {
		t.Errorf("invalid direction and set = %+v, want read over every level", got)
	}
}

func TestBuildQuizzesHasKanji(t *testing.T) {
	cat := domain.NewCatalog(nil, nil, nil, nil, nil)
	if BuildQuizzes(cat).Kanji == nil {
		t.Error("the starter kanji should make a kanji quiz without a data pack")
	}
}
