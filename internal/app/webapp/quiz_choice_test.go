package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const capitalKind study.ItemKind = "capital"

func capitalsDrill() practice.ChoiceDrill {
	return practice.ChoiceDrill{
		Kind: capitalKind, Title: "首都", TitleEN: "Capitals", Hint: "選出首都。", HintEN: "Pick the capital.", Badge: "都",
		Items: []practice.ChoiceItem{
			{Key: "fr", Prompt: "法國", Answer: "Paris", Reading: "ˈpær.ɪs", Wrong: []string{"Lyon", "Nice", "Lille"}},
			{Key: "it", Prompt: "義大利", Answer: "Rome", Wrong: []string{"Milan", "Turin", "Naples"}},
		},
	}
}

func newChoiceTestHandler(t *testing.T) (*Handler, *sqlite.Store) {
	t.Helper()
	return newChoiceTestHandlerWith(t, capitalsDrill())
}

func newChoiceTestHandlerWith(t *testing.T, d practice.ChoiceDrill) (*Handler, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	h, err := newJapaneseHandler(practice.Quizzes{}, Params{
		Scheduler:    practice.NewScheduler(store),
		Language:     &englishForMandarin,
		Drills:       []study.ItemKind{},
		ChoiceDrills: []practice.ChoiceDrill{d},
		Catalog:      &domain.Catalog{},
		Allowlist:    NewAllowlist(""),
		DevMode:      true,
		Sessions:     NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	return h, store
}

// An app can serve a drill this package has never heard of, on its own: the
// drill is asked, graded, scheduled and reviewed, and every shared page that
// lists drills shows it.
func TestAppBringsItsOwnDrill(t *testing.T) {
	h, store := newChoiceTestHandler(t)

	boot := httptest.NewRecorder()
	h.handleBootstrap(boot, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
	want := []offeredDrillView{{Kind: capitalKind, Title: "首都", TitleEN: "Capitals", Hint: "選出首都。", HintEN: "Pick the capital.", Badge: "都"}}
	if got := decodeEnvelope[struct{ Drills []offeredDrillView }](t, boot).Data.Drills; !slices.Equal(got, want) {
		t.Fatalf("bootstrap drills = %+v, want %+v", got, want)
	}

	asked := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=capital&focus=fr", nil))
	if q := asked.Data; asked.View != "choice_quiz" || q.Kind != capitalKind || q.Prompt != "法國" || len(q.Options) != 4 || !slices.Contains(q.Options, "Paris") || !q.First || q.Reading == "" {
		t.Fatalf("question = %s %+v, want the new item with its reading and four options", asked.View, q)
	}
	answer := url.Values{"kind": {"capital"}, "key": {"fr"}, "direction": {asked.Data.Direction}, "picked": {"Lyon"}}
	got := decodeEnvelope[choiceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer))
	if got.View != "choice_result" || got.Data.Correct || got.Data.Answer != "Paris" || got.Data.Kind != capitalKind {
		t.Fatalf("answer = %s %+v, want the miss with the right answer", got.View, got.Data)
	}
	if again := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=capital&focus=fr", nil)).Data; again.First || again.Reading != "" {
		t.Errorf("answered item = %+v, want it asked without the learn card", again)
	}

	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	if len(review.Sections) != 1 || review.Sections[0].Title != "首都" || len(review.Sections[0].Entries) != 1 {
		t.Fatalf("mistakes notebook = %+v, want the missed capital", review.Sections)
	}
	miss := review.Sections[0].Entries[0]
	if retried := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, miss.RetryHref, nil)).Data; miss.Label != "法國：Paris" || retried.ItemKey != "fr" {
		t.Errorf("entry = %+v leads to %+v, want the same item again", miss, retried)
	}

	seedDueProgress(t, store, capitalKind, practice.ChoicePick, "it")
	home := getHome(t, h)
	if len(home.Cards) != 1 || home.Cards[0].Title != "首都" || home.Cards[0].Coverage.Total != 2 || home.TotalDue.Count == 0 {
		t.Errorf("home cards = %+v with %d due, want the drill with its two items", home.Cards, home.TotalDue.Count)
	}
	due := decodeEnvelope[choiceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&only=capital", nil))
	if due.View != "choice_quiz" || due.Data.ItemKey != "it" || !due.Data.FromDueQueue {
		t.Fatalf("due = %s %+v, want the due item from the review queue", due.View, due.Data)
	}

	summary := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/api/summary", url.Values{
		"kind": {"capital"}, "correct": {"0"}, "total": {"1"}, "miss_kind": {"capital"}, "miss_key": {"fr"}, "miss_direction": {practice.ChoicePick},
	})).Data
	if summary.AgainHref != "/ui/quiz?kind=capital" || len(summary.Missed) != 1 || summary.Missed[0].Label != "法國：Paris" {
		t.Errorf("summary = %+v, want the missed item and another round of the drill", summary)
	}

	serve(t, h.handleProgressReset, "/ui/api/progress/reset", url.Values{"kind": {"capital"}})
	if _, found, err := store.Get(t.Context(), 0, capitalKind, practice.ChoicePick, "fr"); err != nil || found {
		t.Errorf("progress after a reset: found = %v (err %v), want none", found, err)
	}
}

func TestChoiceDrillAnswerNeedsAKnownItem(t *testing.T) {
	h, _ := newChoiceTestHandler(t)
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"capital"}, "key": {"es"}, "picked": {"Madrid"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want a forged key refused", rec.Code)
	}
}

func TestDrillOfferRejectsWhatItCannotServe(t *testing.T) {
	named := func(kind study.ItemKind) practice.ChoiceDrill {
		d := capitalsDrill()
		d.Kind = kind
		return d
	}
	h := newTestHandler(t)
	for _, tt := range []struct {
		name    string
		kinds   []study.ItemKind
		brought []practice.ChoiceDrill
		want    string
	}{
		{"nothing", nil, nil, "at least one drill"},
		{"unknown built-in kind", []study.ItemKind{capitalKind}, nil, "not registered"},
		{"built-in kind twice", []study.ItemKind{domain.ItemSentence, domain.ItemSentence}, nil, "listed twice"},
		{"a built-in drill's kind", nil, []practice.ChoiceDrill{named(domain.ItemKana)}, "already taken"},
		{"the shadowing cards' kind", nil, []practice.ChoiceDrill{named(domain.ItemShadow)}, "already taken"},
		{"the review queue's name", nil, []practice.ChoiceDrill{named("due")}, "already taken"},
		{"the same drill twice", nil, []practice.ChoiceDrill{capitalsDrill(), capitalsDrill()}, "already taken"},
		{"an incomplete drill", nil, []practice.ChoiceDrill{{Kind: capitalKind}}, "needs a title"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := h.newDrillOffer(h.courseDrills(), tt.kinds, tt.brought); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("newDrillOffer() error = %v, want one about %q", err, tt.want)
			}
		})
	}
}
