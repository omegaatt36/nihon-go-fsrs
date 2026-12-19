package webapp

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func getHome(t *testing.T, h *Handler) homeView {
	t.Helper()
	got := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/home", nil))
	if got.View != "home" {
		t.Fatalf("view = %q, want home", got.View)
	}
	return got.Data
}

func cardOf(t *testing.T, home homeView, kind study.ItemKind) homeCardView {
	t.Helper()
	i := slices.IndexFunc(home.Cards, func(c homeCardView) bool { return c.Kind == kind })
	if i < 0 {
		t.Fatalf("home has no %s card: %+v", kind, home.Cards)
	}
	return home.Cards[i]
}

func TestHomeShowsEveryDrillCard(t *testing.T) {
	home := getHome(t, newTestHandler(t))
	for kind, title := range map[study.ItemKind]string{domain.ItemKana: "五十音", domain.ItemVocab: "單字", domain.ItemVerb: "動詞"} {
		if got := cardOf(t, home, kind).Title; got != title {
			t.Errorf("%s card title = %q, want %q", kind, got, title)
		}
	}
}

// Without a scheduler the figures are absent, never a misleading zero.
func TestHomeOmitsFiguresWithoutDB(t *testing.T) {
	home := getHome(t, newTestHandler(t))
	if home.TotalDue.Show || home.DueAvailable || home.Streak.Show || home.PlanAvailable {
		t.Errorf("home = %+v, want no figures without a scheduler", home)
	}
	for _, card := range home.Cards {
		if card.Due.Show || card.Coverage.Show {
			t.Errorf("%s card shows figures without a scheduler: %+v", card.Kind, card)
		}
	}
}

// A configured-but-empty DB is a real data source: its total is a shown 0, and
// home offers no due queue that would bounce the learner to an empty screen.
func TestHomeDueCTAUnavailable(t *testing.T) {
	home := getHome(t, newTestHandlerWithDB(t))
	if home.DueAvailable || !home.TotalDue.Show || home.TotalDue.Count != 0 {
		t.Errorf("home due = %+v available %v, want a shown 0 and no due entry", home.TotalDue, home.DueAvailable)
	}
	if home.LearningState != "new" {
		t.Errorf("LearningState = %q, want new for an empty history", home.LearningState)
	}
}

// Seeded rows deliberately use directions other than answerKana's forward
// round-trip, so scoring the answer cannot upsert over a seeded due row.
func TestHomeShowsDueCountsAndCoverageWithDB(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	seedDueProgress(t, store, domain.ItemKana, string(domain.DirectionReverse), "あ")
	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), "会う\tあう")
	seedLearnedProgress(t, store, domain.ItemKana, string(domain.DirectionForward), "か") // gives Coverage.Have something to count

	home := getHome(t, h)
	if home.TotalDue.Count != 2 || !home.DueAvailable {
		t.Errorf("total due = %+v available %v, want 2 and a due entry", home.TotalDue, home.DueAvailable)
	}
	kana := cardOf(t, home, domain.ItemKana)
	// Only the seeded review-state kana counts as learned; the due-seeded one is still new.
	if kana.Due.Count != 1 || kana.Coverage.Have != 1 {
		t.Errorf("kana card = %+v, want 1 due and 1 learned", kana)
	}
	if vocab := cardOf(t, home, domain.ItemVocab); vocab.Due.Count != 1 {
		t.Errorf("vocab card = %+v, want 1 due", vocab)
	}
	// No verb row is due, but the DB is configured, so the card shows a real 0.
	if verb := cardOf(t, home, domain.ItemVerb); !verb.Due.Show || verb.Due.Count != 0 {
		t.Errorf("verb card = %+v, want a shown 0", verb)
	}
}

func TestHomeAdminEntryFollowsAdminID(t *testing.T) {
	if getHome(t, newTestHandler(t)).IsAdmin {
		t.Error("home offers the admin entry with no admin ID configured")
	}

	cat := testutil.Catalog()
	quizzes := practice.BuildQuizzes(cat)
	h, err := newHandler(Params{
		Quiz:            quizzes.Kana,
		WordQuiz:        quizzes.Word,
		VerbQuiz:        quizzes.Verb,
		ParticleQuiz:    quizzes.Particle,
		ClozeQuiz:       quizzes.Cloze,
		KanjiQuiz:       quizzes.Kanji,
		Catalog:         cat,
		Allowlist:       NewAllowlist(""),
		DevMode:         true,
		AdminTelegramID: 42,
		Sessions:        NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	putSession(t, h.sessions, "test-session", 42)
	t.Cleanup(func() { h.sessions.Close() })
	if !getHome(t, h).IsAdmin {
		t.Error("home lacks the admin entry for the configured admin")
	}
}

// Without a reminder settings store the reminder page is a dead end (POST
// would 503), so home must not offer it.
func TestHomeOmitsReminderLinkWithoutStore(t *testing.T) {
	if getHome(t, newTestHandler(t)).ReminderConfigured {
		t.Error("home offers reminder settings with no settings store")
	}
}

func TestHomeIgnoresStaleDueCountsForDisabledDrills(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	h.particleQuiz = nil
	seedDueProgress(t, store, domain.ItemParticle, domain.ParticleFill, "水\tみず")

	home := getHome(t, h)
	if home.TotalDue.Count != 0 || home.DueAvailable {
		t.Errorf("home due = %+v available=%v, want 0 and false when particle drill is disabled", home.TotalDue, home.DueAvailable)
	}
}

func TestHomeKanjiProgressIncludesAllLevels(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	kanji := []domain.Kanji{
		{Char: "一", On: []string{"イチ"}, Meaning: "一", MeaningEN: "one", Level: domain.LevelN5},
		{Char: "二", On: []string{"ニ"}, Meaning: "二", MeaningEN: "two", Level: domain.LevelN5},
		{Char: "三", On: []string{"サン"}, Meaning: "三", MeaningEN: "three", Level: domain.LevelN5},
		{Char: "四", On: []string{"シ"}, Meaning: "四", MeaningEN: "four", Level: domain.LevelN5},
		{Char: "漢", On: []string{"カン"}, Meaning: "漢", MeaningEN: "Han", Level: domain.LevelN4},
	}
	h.kanjiQuiz = practice.NewKanjiQuiz(kanji)
	for _, set := range allWordSets {
		h.kanjiPoolKeys[set] = h.kanjiQuiz.PoolKeys(set)
	}
	seedLearnedProgress(t, store, domain.ItemKanji, string(domain.KanjiRead), "漢")

	card := cardOf(t, getHome(t, h), domain.ItemKanji)
	if card.Coverage.Total != len(kanji) || card.Coverage.Have != 1 {
		t.Errorf("kanji coverage = %+v, want Have=1 Total=%d", card.Coverage, len(kanji))
	}
}

func TestHomeMarksStartedDrills(t *testing.T) {
	started := func(cards []homeCardView) map[study.ItemKind]bool {
		out := map[study.ItemKind]bool{}
		for _, c := range cards {
			if c.Started {
				out[c.Kind] = true
			}
		}
		return out
	}
	t.Run("only drills with answers count as started", func(t *testing.T) {
		h, store := newTestHandlerWithStore(t)
		if got := started(getHome(t, h).Cards); len(got) != 0 {
			t.Fatalf("started = %v, want none for a new learner", got)
		}
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemCounter, "reading", "本\t3", false, study.InputChoice, time.Now(), study.AnswerAttempt{}); err != nil {
			t.Fatal(err)
		}
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), h.vocabPoolKeys[domain.SetN5][0])
		got := started(getHome(t, h).Cards)
		if !got[domain.ItemCounter] || !got[domain.ItemVocab] || len(got) != 2 {
			t.Errorf("started = %v, want the counter drill and vocabulary", got)
		}
	})
	t.Run("every drill counts as started without a history", func(t *testing.T) {
		home := getHome(t, newTestHandler(t))
		if got := started(home.Cards); len(got) != len(home.Cards) {
			t.Errorf("started = %v, want all %d drills", got, len(home.Cards))
		}
	})
}
