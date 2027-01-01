package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

func TestMemoryAidForACourseWord(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord)
	h.devMode = true
	importEnglishCourse(t, h)
	if href := h.detailHref(drill.KindLessonWord, "station"); href != "" {
		t.Errorf("an app that keeps no memory aids links to %q", href)
	}
	if rec := serveStatus(h.serveFrontend, "/ui/word", nil); rec.Code != http.StatusNotFound {
		t.Errorf("an app that keeps no memory aids has the page of a word: status %d", rec.Code)
	}
	h.mnemonics = store
	if rec := serveStatus(h.serveFrontend, "/ui/word", nil); rec.Code != http.StatusOK {
		t.Errorf("opening the page from its address: status %d", rec.Code)
	}
	usage := newFakeAIUsage()
	gemini := newFakeGemini(t, http.StatusOK, geminiTextReply(t, `{"tip":" 火車在這裡站著等你。 ","examples":[{"text":"The station is near.","reading":"","meaning":"車站很近。"}]}`))
	h.ai = testAI(t, gemini, usage, map[ai.Feature]int{ai.Mnemonic: 5})
	open := func(key string) courseWordView {
		t.Helper()
		return decodeEnvelope[courseWordView](t, serve(t, h.signedIn(h.handleCourseWord), "/ui/api/word?key="+url.QueryEscape(key), nil)).Data
	}
	ask := func(key string) int {
		t.Helper()
		return serveStatus(h.signedIn(h.courseMnemonics().Write), "/ui/api/mnemonic", url.Values{"key": {key}}).Code
	}
	if got := open("station"); got.Meaning != "車站" || got.Lesson != 1 || got.MnemonicAllowed {
		t.Errorf("word = %+v, want its meaning and no aid for a word never missed", got)
	}
	if code := ask("station"); code != http.StatusForbidden {
		t.Errorf("an aid for a word never missed: status %d, want 403", code)
	}
	for range 2 {
		if err := h.scheduler.RecordAnswer(t.Context(), 0, drill.KindLessonWord, drill.LessonWordRecall, "station", false, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := open("station"); got.Wrong != 2 || !got.MnemonicAllowed || got.Mnemonic != nil {
		t.Errorf("word = %+v, want an aid on offer after two misses", got)
	}
	if code := ask("station"); code != http.StatusOK || usage.total(ai.Mnemonic) != 1 {
		t.Fatalf("status %d, %d counted", code, usage.total(ai.Mnemonic))
	}
	if prompt := modelPrompt(t, gemini); !strings.Contains(prompt, `{"Word":"station","Reading":"ˈsteɪ.ʃən","Meaning":"車站"}`) {
		t.Errorf("prompt = %s, want the word as the course has it", prompt)
	}
	want := webpart.MnemonicExampleView{Japanese: "The station is near.", Meaning: "車站很近。"}
	if got := open("station").Mnemonic; got == nil || got.Tip != "火車在這裡站著等你。" || len(got.Examples) != 1 || got.Examples[0] != want {
		t.Errorf("saved aid = %+v", got)
	}
	if code := ask("harbour"); code != http.StatusNotFound {
		t.Errorf("a word of no course: status %d, want 404", code)
	}

	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/api/review", nil)).Data
	if len(review.Sections) != 1 || len(review.Sections[0].Entries) != 1 || review.Sections[0].Entries[0].DetailHref != "/ui/word?key=station" || !review.MnemonicAvailable {
		t.Errorf("mistakes = %+v, want a link to the word", review.Sections)
	}
}
