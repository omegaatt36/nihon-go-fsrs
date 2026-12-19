package otp

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConsumeIsSingleUse(t *testing.T) {
	s := New()
	code, err := s.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if id, ok := s.Consume(code); ok && id == 42 {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if got := successes.Load(); got != 1 {
		t.Fatalf("successful consumptions = %d, want 1", got)
	}
}

func TestIssueReplacesPreviousAndExpiredCodesFail(t *testing.T) {
	s := New()
	first, err := s.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Consume(first); ok {
		t.Fatal("previous code accepted")
	}
	s.codes[second] = entry{userID: 42, expires: time.Now().Add(-time.Second)}
	if _, ok := s.Consume(second); ok {
		t.Fatal("expired code accepted")
	}
}

func TestOnConsumeFiresOnceAfterLogin(t *testing.T) {
	s := New()
	code, err := s.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	fired := make(chan struct{}, 4)
	s.OnConsume(code, func() { fired <- struct{}{} })

	select {
	case <-fired:
		t.Fatal("callback ran before the code was used")
	case <-time.After(20 * time.Millisecond):
	}
	if _, ok := s.Consume(code); !ok {
		t.Fatal("code rejected")
	}
	if _, ok := s.Consume(code); ok {
		t.Fatal("code accepted twice")
	}
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("callback did not run after the code was used")
	}
	select {
	case <-fired:
		t.Fatal("callback ran twice")
	case <-time.After(20 * time.Millisecond):
	}
}

// A login that beats the bot's own bookkeeping must still get its follow-up.
func TestOnConsumeRunsWhenCodeAlreadyUsed(t *testing.T) {
	s := New()
	code, err := s.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Consume(code); !ok {
		t.Fatal("code rejected")
	}
	fired := make(chan struct{}, 1)
	s.OnConsume(code, func() { fired <- struct{}{} })
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("callback did not run for an already-consumed code")
	}
}

func TestOnConsumeSkippedForReplacedAndExpiredCodes(t *testing.T) {
	s := New()
	first, _ := s.Issue(42)
	fired := make(chan struct{}, 2)
	s.OnConsume(first, func() { fired <- struct{}{} })
	second, _ := s.Issue(42) // replaces first
	_ = second
	if _, ok := s.Consume(first); ok {
		t.Fatal("replaced code accepted")
	}

	third, _ := s.Issue(7)
	s.OnConsume(third, func() { fired <- struct{}{} })
	s.mu.Lock()
	e := s.codes[third]
	e.expires = time.Now().Add(-time.Second)
	s.codes[third] = e
	s.mu.Unlock()
	if _, ok := s.Consume(third); ok {
		t.Fatal("expired code accepted")
	}

	select {
	case <-fired:
		t.Fatal("callback ran for a code that never logged anyone in")
	case <-time.After(50 * time.Millisecond):
	}
}
