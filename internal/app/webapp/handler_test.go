package webapp

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Wires the real quizzes over the test fixture catalog end to end.
// Requests use a seeded session for user 0.
func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	cat := testutil.Catalog()
	quizzes := practice.BuildQuizzes(cat)
	h, err := newHandler(Params{
		Quiz:          quizzes.Kana,
		WordQuiz:      quizzes.Word,
		VerbQuiz:      quizzes.Verb,
		AdjectiveQuiz: quizzes.Adjective,
		ParticleQuiz:  quizzes.Particle,
		ClozeQuiz:     quizzes.Cloze,
		KanjiQuiz:     quizzes.Kanji,
		Catalog:       cat,
		Allowlist:     NewAllowlist(""),
		DevMode:       true,
		Sessions:      NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		// The session janitor goroutine leaks across tests without Close.
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	putSession(t, h.sessions, "test-session", 0)
	return h
}

// The view name tells the frontend which question screen to show; typing falls
// back to choice wherever the drill cannot grade a typed answer.
func TestQuizDispatch(t *testing.T) {
	cases := []struct {
		name     string
		url      string
		wantView string
	}{
		{"kana choice", "/ui/quiz?mode=hiragana&direction=forward&set=seion", "quiz"},
		{"kana typing", "/ui/quiz?mode=hiragana&direction=forward&set=seion&input=type", "type_kana"},
		{"vocab choice", "/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n5", "vocab_quiz"},
		{"vocab typing for kanji-reading", "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=n5&input=type&focus=%E6%B0%B4%09%E3%81%BF%E3%81%9A", "type_vocab"},
		{"vocab typing for reading_to_meaning falls back to choice", "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=n5&input=type", "vocab_quiz"},
		{"vocab typing for meaning_to_reading", "/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n5&input=type", "type_vocab"},
		{"verb choice", "/ui/quiz?kind=verb&form=te&set=n5", "verb_quiz"},
		{"verb ignores input=type", "/ui/quiz?kind=verb&form=masu&set=n5&input=type", "verb_quiz"},
		{"adjective choice", "/ui/quiz?kind=adjective&form=past&set=n5", "adjective_quiz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			if got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, tc.url, nil)).View; got != tc.wantView {
				t.Errorf("view = %q, want %q", got, tc.wantView)
			}
		})
	}
}

func TestScoreAccepted(t *testing.T) {
	accepted := []string{"会う", "逢う", "遭う"}
	cases := []struct {
		name     string
		picked   string
		accepted []string
		want     bool
	}{
		{"matches primary", "会う", accepted, true},
		{"matches alt spelling", "逢う", accepted, true},
		{"matches second alt", "遭う", accepted, true},
		{"no match", "誤答", accepted, false},
		{"case-insensitive romaji", "Au", []string{"au", "あう"}, true},
		{"whitespace-tolerant", "  会う  ", accepted, true},
		{"empty accepted list scores nothing", "", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scoreAccepted(tc.picked, tc.accepted); got != tc.want {
				t.Fatalf("scoreAccepted(%q, %v) = %v, want %v", tc.picked, tc.accepted, got, tc.want)
			}
		})
	}
}

// A typed alternate spelling scores correct because the server reads the word's
// Alts from the catalog, not from anything the form sends.
func TestVocabAnswerAcceptsCatalogAltSpelling(t *testing.T) {
	var word domain.Word
	for _, w := range testutil.Words() {
		if len(w.Alts) > 0 && w.Kanji != "" {
			word = w
			break
		}
	}
	if word.Kanji == "" {
		t.Fatal("catalog has no word with an alternate spelling")
	}
	h := newTestHandler(t)
	form := url.Values{"kind": {"vocab"}, "key": {word.ItemKey()}, "direction": {"meaning_to_reading"}, "set": {"all"}, "input": {"type"}, "picked": {word.Alts[0]}}
	got := decodeEnvelope[vocabAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form))
	if got.View != "vocab_result" || !got.Data.Correct {
		t.Errorf("alt spelling %q of %q: view %q correct %v, want vocab_result and correct", word.Alts[0], word.Kanji, got.View, got.Data.Correct)
	}
	if got.Data.Word.ItemKey() != word.ItemKey() || got.Data.Word.English != word.English {
		t.Errorf("result word = %+v, want the catalog record of %q", got.Data.Word, word.ItemKey())
	}
}

// A forged answer field cannot score: the server grades against the catalog.
func TestAnswerIgnoresClientAnswerFields(t *testing.T) {
	h := newTestHandler(t)
	word := findWord(t, domain.LevelN5)
	form := url.Values{"kind": {"vocab"}, "key": {word.ItemKey()}, "direction": {"kanji_to_reading"}, "picked": {"forged"}, "correct": {"forged"}, "accept": {"forged"}}
	if got := decodeEnvelope[vocabAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)); got.Data.Correct {
		t.Error("a forged correct/accept field scored the answer correct")
	}
}

func TestAnswerRejectsUnknownItemAndKind(t *testing.T) {
	h := newTestHandler(t)
	for name, form := range map[string]url.Values{
		"unknown vocab key":   {"kind": {"vocab"}, "key": {"nope"}, "picked": {"x"}},
		"unknown kana key":    {"kind": {"kana"}, "key": {"nope"}, "picked": {"x"}},
		"unknown verb key":    {"kind": {"verb"}, "key": {"nope"}, "picked": {"x"}},
		"unknown sentence":    {"kind": {"cloze"}, "key": {"nope"}, "prefix": {""}, "picked": {"x"}},
		"forged prefix":       {"kind": {"particle"}, "key": {testutil.Particles()[0].Key}, "prefix": {"forged"}, "picked": {"は"}},
		"missing kind":        {"key": {"あ"}, "picked": {"あ"}},
		"unknown kind":        {"kind": {"nope"}, "key": {"あ"}, "picked": {"あ"}},
		"empty kana identity": {"kind": {"kana"}, "picked": {"あ"}},
	} {
		t.Run(name, func(t *testing.T) {
			if rec := serveStatus(h.handleAnswer, "/ui/answer", form); rec.Code != 400 {
				t.Errorf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestVerbAnswerRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=all", nil))
	if q.View != "verb_quiz" || q.Data.Form != domain.FormTe || q.Data.Answer == "" {
		t.Fatalf("question = %q %+v, want a te-form verb_quiz", q.View, q.Data)
	}

	post := func(picked string) verbAnswerView {
		form := url.Values{"kind": {"verb"}, "form": {"te"}, "set": {"all"}, "key": {q.Data.Word.ItemKey()}, "picked": {picked}}
		return decodeEnvelope[verbAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	right := post(q.Data.Answer)
	if !right.Correct || right.Answer != q.Data.Answer {
		t.Errorf("correct answer %q scored %+v", q.Data.Answer, right)
	}
	// Verbs like 分かる have no potential or imperative, so only the forms the verb takes are rows.
	wantRows := 0
	for _, f := range domain.VerbForms {
		if domain.HasForm(q.Data.Word.Kanji, q.Data.Word.Kana, f) {
			wantRows++
		}
	}
	if len(right.Forms) != wantRows || !slices.ContainsFunc(right.Forms, func(r verbFormRow) bool { return r.Tested && r.Value == q.Data.Answer }) {
		t.Errorf("paradigm rows = %+v, want the %d forms %s takes with the tested te-form marked", right.Forms, wantRows, q.Data.Word.Kanji)
	}
	wrong := post("ZZZ-WRONG-ON-PURPOSE")
	if wrong.Correct || wrong.Picked != "ZZZ-WRONG-ON-PURPOSE" {
		t.Errorf("wrong answer scored %+v, want incorrect with the pick echoed", wrong)
	}
}

// Pins that the requested form/set reach VerbQuiz.Generate instead of the
// Masu/AllWords defaults.
func TestVerbQuizFormAndSetSelectFromQuery(t *testing.T) {
	h := newTestHandler(t)
	for _, tc := range []struct {
		form domain.VerbForm
		set  string
	}{
		{domain.FormMasu, "n5"},
		{domain.FormTa, "n4"},
		{domain.FormNai, "all"},
		{domain.FormPotential, "n5"},
		{domain.FormCausative, "all"},
	} {
		t.Run(string(tc.form)+"/"+tc.set, func(t *testing.T) {
			q := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form="+string(tc.form)+"&set="+tc.set, nil)).Data
			if q.Form != tc.form {
				t.Errorf("form = %q, want %q", q.Form, tc.form)
			}
			if tc.set != "all" && !strings.EqualFold(string(q.Word.Level), tc.set) {
				t.Errorf("set=%s drew a %s verb", tc.set, q.Word.Level)
			}
		})
	}
}

// Stats and review iterate per-kind sections, so recorded verb answers must
// surface a 動詞 section in both.
func TestVerbSectionsAppearInStatsAndReview(t *testing.T) {
	h := newTestHandlerWithDB(t)
	answerVerb(t, h, true) // wrong on purpose: lands in both stats and review (wrong > 0)

	if body := serve(t, h.handleStats, "/ui/stats", nil).Body.String(); !strings.Contains(body, "動詞") {
		t.Errorf("stats missing the 動詞 section:\n%s", firstLineExcerpt(body))
	}
	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	i := slices.IndexFunc(review.Sections, func(s reviewSectionView) bool { return s.Title == "動詞" })
	if i < 0 || len(review.Sections[i].Entries) == 0 || !strings.Contains(review.Sections[i].Entries[0].RetryHref, "kind=verb") {
		t.Errorf("review sections = %+v, want a 動詞 entry retrying kind=verb", review.Sections)
	}
}

func answerVerb(t *testing.T, h *Handler, wrong bool) {
	t.Helper()
	q := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=masu&set=all", nil)).Data
	picked := q.Answer
	if wrong {
		picked = "WRONG-ON-PURPOSE"
	}
	serve(t, h.handleAnswer, "/ui/answer", url.Values{"kind": {"verb"}, "form": {"masu"}, "set": {"all"}, "key": {q.Word.ItemKey()}, "picked": {picked}})
}

// Regression pin: questions once autoplayed their own clip, so a kanji→reading
// question pronounced the very answer being asked for.
func TestQuizWithholdsAnswerAudio(t *testing.T) {
	cases := []struct {
		name      string
		url       string
		wantAudio bool
		why       string
	}{
		{"vocab kanji to reading", "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=n5&focus=%E6%B0%B4%09%E3%81%BF%E3%81%9A", false, "the clip pronounces exactly the reading being asked for"},
		{"vocab kanji to reading, typed", "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=n5&input=type&focus=%E6%B0%B4%09%E3%81%BF%E3%81%9A", false, "typing the answer doesn't make hearing it any less of a giveaway"},
		{"vocab meaning to kanji", "/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n5", false, "hearing the reading reduces the question to matching a spelling to a sound"},
		{"vocab reading to meaning", "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=n5", true, "the prompt already is the reading, so the clip adds no answer information"},
		{"kana romaji to glyph", "/ui/quiz?mode=hiragana&direction=forward&set=seion", false, "speaking the glyph is speaking the answer"},
		{"kana glyph to romaji", "/ui/quiz?mode=hiragana&direction=reverse&set=seion", false, "speaking the romaji is speaking the answer"},
		{"kana listening", "/ui/quiz?mode=hiragana&direction=listening&set=seion", true, "the clip is the prompt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			got := decodeEnvelope[struct{ PromptAudio bool }](t, serve(t, h.handleQuiz, tc.url, nil)).Data.PromptAudio
			if got != tc.wantAudio {
				t.Errorf("PromptAudio = %v, want %v — %s", got, tc.wantAudio, tc.why)
			}
		})
	}
}

// Isolates the helper so a new direction missing from the table fails fast in
// one lookup. Listening is the carve-out where audio IS the prompt.
func TestPromptAudioAllowedByDirection(t *testing.T) {
	cases := []struct {
		d    domain.WordDirection
		want bool
	}{
		{domain.WordKanjiReading, false},
		{domain.WordReadingMeaning, true},
		{domain.WordMeaningReading, false},
		{domain.WordListening, true},
	}
	for _, c := range cases {
		if got := promptAudioAllowed(c.d); got != c.want {
			t.Errorf("promptAudioAllowed(%s) = %v, want %v", c.d, got, c.want)
		}
	}
}

// Withholding question audio is acceptable only while the result still carries
// the clip for playback.
func TestVocabResultKeepsAudio(t *testing.T) {
	var word domain.Word
	for _, w := range testutil.Words() {
		if w.Audio != "" {
			word = w
			break
		}
	}
	h := newTestHandler(t)
	form := url.Values{"kind": {"vocab"}, "key": {word.ItemKey()}, "direction": {"kanji_to_reading"}, "picked": {word.Kana}}
	if got := decodeEnvelope[vocabAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data.Word.Audio; got != word.Audio {
		t.Errorf("result audio = %q, want %q", got, word.Audio)
	}
}

// The listening question must not expose the word in its prompt or options.
func TestVocabQuizListeningWithholdsKanjiKana(t *testing.T) {
	h := newTestHandler(t)
	for range 20 {
		q := decodeEnvelope[vocabQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=listening&set=n5", nil)).Data
		if !q.PromptAudio || q.Prompt != "" {
			t.Fatalf("listening question: PromptAudio %v Prompt %q, want audio and no visible prompt", q.PromptAudio, q.Prompt)
		}
		// Options are glosses; a Chinese gloss may share the word's characters, so
		// only an option that is the spelling itself would give the answer away.
		for _, opt := range q.Options {
			if opt == q.Word.Kanji || opt == q.Word.Kana {
				t.Fatalf("listening option %q is the word's own spelling", opt)
			}
		}
	}
}
