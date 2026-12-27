package webapp

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func getDueVocab(t *testing.T, h *Handler) japanese.VocabQuizView {
	t.Helper()
	got := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "vocab_quiz" {
		t.Fatalf("view = %q, want vocab_quiz", got.View)
	}
	return got.Data
}

func TestDueQuizVocabAudioGatingByDirection(t *testing.T) {
	cases := []struct {
		name      string
		direction domain.WordDirection
		wantAudio bool
		why       string
	}{
		{
			name: "kanji to reading", direction: domain.WordKanjiReading,
			wantAudio: false, why: "the clip pronounces exactly the reading being asked for",
		},
		{
			name: "meaning to kanji", direction: domain.WordMeaningReading,
			wantAudio: false, why: "hearing the reading reduces the question to matching a spelling to a sound",
		},
		{
			name: "reading to meaning", direction: domain.WordReadingMeaning,
			wantAudio: true, why: "the prompt already is the reading, so the clip adds no answer information",
		},
		{
			name: "listening", direction: domain.WordListening,
			wantAudio: true, why: "the clip is the prompt, not a leak — autoplay is the whole point of the direction",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			word := findWord(t, domain.LevelN5)
			seedDueProgress(t, store, domain.ItemVocab, string(tc.direction), word.ItemKey())

			q := getDueVocab(t, h)
			if q.Direction != tc.direction {
				t.Fatalf("direction = %q, want the due item's own %q", q.Direction, tc.direction)
			}
			if q.PromptAudio != tc.wantAudio {
				t.Errorf("PromptAudio = %v, want %v (direction %s) — %s", q.PromptAudio, tc.wantAudio, tc.direction, tc.why)
			}
		})
	}
}

func findOkuriganaWords(t *testing.T, n int) []domain.Word {
	t.Helper()
	var out []domain.Word
	for _, w := range testutil.Words() {
		if !formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			continue
		}
		affixes, ok := domain.SplitAffixes(w.Kanji, w.Kana)
		if !ok || (affixes.Prefix == "" && affixes.Suffix == "") {
			continue
		}
		out = append(out, w)
		if len(out) == n {
			break
		}
	}
	if len(out) < n {
		t.Fatalf("only found %d okurigana-bearing words in testutil.Words(), want %d", len(out), n)
	}
	return out
}

func TestDueQuizVocabOptionsStayAlignedWithVisibleKana(t *testing.T) {
	for _, word := range findOkuriganaWords(t, 20) {
		t.Run(word.Kanji, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			seedDueProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), word.ItemKey())

			q := getDueVocab(t, h)
			if q.Word.ItemKey() != word.ItemKey() {
				t.Fatalf("served %q, want the due item %q (not a random pick)", q.Word.ItemKey(), word.ItemKey())
			}
			options := q.Options
			if len(options) != 4 {
				t.Fatalf("got %d options, want 4: %v", len(options), options)
			}
			seen := map[string]struct{}{}
			for _, opt := range options {
				if _, dup := seen[opt]; dup {
					t.Fatalf("duplicate option %q in %v", opt, options)
				}
				seen[opt] = struct{}{}
			}

			affixes, ok := domain.SplitAffixes(word.Kanji, word.Kana)
			if !ok {
				t.Fatalf("SplitAffixes(%q, %q) failed unexpectedly (findOkuriganaWords already filtered on ok)", word.Kanji, word.Kana)
			}

			if q.StemOnly {
				answer := affixes.Reading
				if !slices.Contains(options, answer) {
					t.Fatalf("stem-only answer %q missing from options %v", answer, options)
				}
				morae := domain.MoraCount(answer)
				for _, opt := range options {
					if domain.MoraCount(opt) != morae {
						t.Errorf("stem-only option %q has %d morae, answer %q has %d — length narrows the choice",
							opt, domain.MoraCount(opt), answer, morae)
					}
				}
				return
			}

			if !slices.Contains(options, word.Kana) {
				t.Fatalf("answer %q missing from options %v", word.Kana, options)
			}
			for _, opt := range options {
				if !affixes.SharesVisibleAffixes(opt) {
					t.Errorf("%s (prefix %q suffix %q): option %q doesn't carry the prompt's visible kana, "+
						"so the answer is findable without reading the kanji: %v",
						word.Kanji, affixes.Prefix, affixes.Suffix, opt, options)
				}
			}
		})
	}
}

func TestKanaDrillSkipsHiraganaLoanwordRows(t *testing.T) {
	resolves := newTestHandler(t).drills[domain.ItemKana].Askable(t.Context(), 0)
	loanword := domain.Gaikoku[0].ItemKey()
	tests := []struct {
		name      string
		direction string
		key       string
		want      bool
	}{
		{"hiragana seion", domain.KanaProgressDirection(domain.ModeHiragana, domain.DirectionForward), "あ", true},
		{"hiragana loanword", domain.KanaProgressDirection(domain.ModeHiragana, domain.DirectionForward), loanword, false},
		{"katakana loanword", domain.KanaProgressDirection(domain.ModeKatakana, domain.DirectionForward), loanword, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolves(practice.DueItem{Kind: domain.ItemKana, Direction: tt.direction, ItemKey: tt.key})
			if err != nil || got != tt.want {
				t.Errorf("resolves = (%v, %v), want %v", got, err, tt.want)
			}
		})
	}
}

func TestLoanwordReviewLifecycle(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	key := domain.Gaikoku[0].ItemKey()

	asked := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?mode=hiragana&direction=forward&set=gaikoku&focus="+url.QueryEscape(key), nil))
	if asked.Data.Mode != domain.ModeKatakana || asked.Data.Hiragana != key {
		t.Fatalf("asked (%s, %s), want (katakana, %s)", asked.Data.Mode, asked.Data.Hiragana, key)
	}

	serve(t, h.handleAnswer, "/ui/answer", answerForm(asked.View, asked.Data, asked.Data.Answer))
	katakana := domain.KanaProgressDirection(domain.ModeKatakana, domain.DirectionForward)
	for direction, want := range map[string]bool{katakana: true, string(domain.DirectionForward): false} {
		_, found, err := store.Get(t.Context(), 0, domain.ItemKana, direction, key)
		if err != nil || found != want {
			t.Errorf("progress in %q: found = %v (err %v), want %v", direction, found, err, want)
		}
	}

	seedDueProgress(t, store, domain.ItemKana, katakana, key)
	due := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.View != "quiz" || due.Data.Mode != domain.ModeKatakana || due.Data.Hiragana != key {
		t.Errorf("due question = %s (%s, %s), want quiz (katakana, %s)", due.View, due.Data.Mode, due.Data.Hiragana, key)
	}
}

func TestLegacyHiraganaLoanwordProgress(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	key := domain.Gaikoku[0].ItemKey()
	legacy := domain.KanaProgressDirection(domain.ModeHiragana, domain.DirectionForward)
	seedDueProgress(t, store, domain.ItemKana, legacy, key)

	if got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)); got.View != "due_unavailable" {
		t.Errorf("due view = %s (%s), want due_unavailable", got.View, got.Data.Hiragana)
	}

	href := h.reviewRetryHref(domain.ItemKana, key, legacy, false)
	if !strings.Contains(href, "mode=katakana") {
		t.Fatalf("retry href = %s, want katakana mode", href)
	}
	retry := decodeEnvelope[question](t, serve(t, h.handleQuiz, href, nil))
	if retry.Data.Hiragana != key || retry.Data.Mode != domain.ModeKatakana {
		t.Errorf("retry asked (%s, %s), want (katakana, %s)", retry.Data.Mode, retry.Data.Hiragana, key)
	}
}
