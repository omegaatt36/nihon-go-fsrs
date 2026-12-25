package webapp

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestServerReleasesJanitorOnHandlerFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if _, err := NewServer("127.0.0.1:0", japaneseParams(practice.Quizzes{}, Params{SessionRepo: newMemorySessionRepo(), SessionCookieName: "bad cookie"})); err == nil {
			t.Fatal("invalid cookie accepted")
		}
		synctest.Wait()
	})
}

func TestServerStopLeavesInjectedSessionsOpen(t *testing.T) {
	sessions := NewSessionStore(newMemorySessionRepo())
	defer sessions.Close()
	s, err := NewServer("", japaneseParams(practice.Quizzes{}, Params{Sessions: sessions}))
	if err != nil {
		t.Fatal(err)
	}
	s.srv = &http.Server{}
	if err := s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sessions.stop:
		t.Fatal("server closed the caller's session store")
	default:
	}
}
