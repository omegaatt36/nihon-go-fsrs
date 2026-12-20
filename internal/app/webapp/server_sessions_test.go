package webapp

import (
	"net/http"
	"testing"
	"testing/synctest"
)

func TestServerReleasesJanitorOnHandlerFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewServer("127.0.0.1:0", Params{SessionRepo: newMemorySessionRepo(), SessionCookieName: "bad cookie"})
		if err := s.Start(t.Context()); err == nil {
			t.Fatal("invalid cookie accepted")
		}
		synctest.Wait()
	})
}

func TestServerStopLeavesInjectedSessionsOpen(t *testing.T) {
	sessions := NewSessionStore(newMemorySessionRepo(), sessionMaxAge)
	defer sessions.Close()
	s := NewServer("", Params{Sessions: sessions})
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
