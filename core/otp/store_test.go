package otp

import (
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConsumeIsSingleUse(t *testing.T) {
	s := New()
	code, err := s.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if id, ok, _ := s.Consume(t.Context(), code); ok && id == 42 {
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
	first, err := s.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Consume(t.Context(), first); ok {
		t.Fatal("previous code accepted")
	}
	expire(t, s, second, 42)
	if _, ok, _ := s.Consume(t.Context(), second); ok {
		t.Fatal("expired code accepted")
	}
}

func TestOnConsumeFiresOnceAfterLogin(t *testing.T) {
	s := New()
	code, err := s.Issue(t.Context(), 42)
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
	if _, ok, _ := s.Consume(t.Context(), code); !ok {
		t.Fatal("code rejected")
	}
	if _, ok, _ := s.Consume(t.Context(), code); ok {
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
	code, err := s.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Consume(t.Context(), code); !ok {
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
	first, _ := s.Issue(t.Context(), 42)
	fired := make(chan struct{}, 2)
	s.OnConsume(first, func() { fired <- struct{}{} })
	second, _ := s.Issue(t.Context(), 42) // replaces first
	_ = second
	if _, ok, _ := s.Consume(t.Context(), first); ok {
		t.Fatal("replaced code accepted")
	}

	third, _ := s.Issue(t.Context(), 7)
	s.OnConsume(third, func() { fired <- struct{}{} })
	expire(t, s, third, 7)
	if _, ok, _ := s.Consume(t.Context(), third); ok {
		t.Fatal("expired code accepted")
	}

	select {
	case <-fired:
		t.Fatal("callback ran for a code that never logged anyone in")
	case <-time.After(50 * time.Millisecond):
	}
}

// expire puts code's end in the past, as if it had not been used in time.
func expire(t *testing.T, s *Store, code string, userID int64) {
	t.Helper()
	if err := s.codes.PutCode(t.Context(), hash(code), userID, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestConsumeAcceptsACodeAsPeopleTypeIt(t *testing.T) {
	code := "10AB-CD10"
	for _, typed := range []string{"10AB-CD10", "10abcd10", " 10ab cd10 ", "loab-cdIO"} {
		t.Run(typed, func(t *testing.T) {
			s := New()
			if err := s.codes.PutCode(t.Context(), hash(code), 42, time.Now().Add(Lifetime)); err != nil {
				t.Fatal(err)
			}
			if id, ok, err := s.Consume(t.Context(), typed); err != nil || !ok || id != 42 {
				t.Errorf("Consume(%q) = %d, %v, %v, want 42", typed, id, ok, err)
			}
		})
	}
}

func TestIssuedCodesAreEasyToType(t *testing.T) {
	s := New()
	form := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	seen := make(map[string]bool)
	for range 200 {
		code, err := s.Issue(t.Context(), 42)
		if err != nil {
			t.Fatal(err)
		}
		if !form.MatchString(code) {
			t.Fatalf("code = %q, want two groups of four unambiguous characters", code)
		}
		if seen[code] {
			t.Fatalf("code %q was issued twice", code)
		}
		seen[code] = true
	}
}
