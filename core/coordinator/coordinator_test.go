package coordinator

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type serverSpy struct {
	name    string
	start   func(context.Context) error
	stopErr error
	stopped *[]string
}

func (s serverSpy) Name() string                    { return s.name }
func (s serverSpy) Description() string             { return s.name }
func (s serverSpy) Start(ctx context.Context) error { return s.start(ctx) }
func (s serverSpy) Stop(context.Context) error {
	*s.stopped = append(*s.stopped, s.name)
	return s.stopErr
}

func TestFailureCancelsSiblingsBeforeCleanup(t *testing.T) {
	startErr := errors.New("bind failed")
	firstErr := errors.New("close first")
	secondErr := errors.New("close second")
	var stopped []string
	c := New()
	done := make(chan struct{})
	c.Register(serverSpy{name: "first", stopped: &stopped, stopErr: firstErr, start: func(ctx context.Context) error {
		<-ctx.Done()
		close(done)
		return ctx.Err()
	}})
	c.Register(serverSpy{name: "second", stopped: &stopped, stopErr: secondErr, start: func(context.Context) error {
		return startErr
	}})
	err := c.Run(t.Context())
	for _, want := range []error{startErr, firstErr, secondErr} {
		if !errors.Is(err, want) {
			t.Errorf("Run error %v does not include %v", err, want)
		}
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected sibling cancellation: %v", err)
	}
	select {
	case <-done:
	default:
		t.Fatal("sibling still running")
	}
	if !slices.Equal(stopped, []string{"second", "first"}) {
		t.Fatalf("stop order %v", stopped)
	}
}

func TestCancellationDuringStartup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stopped []string
	c := New()
	c.Register(serverSpy{name: "web", stopped: &stopped, start: func(ctx context.Context) error {
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}})
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stopped, []string{"web"}) {
		t.Fatalf("stopped %v", stopped)
	}
}

func TestCancellationDoesNotHideAnotherFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stopped []string
	failure := errors.New("initialization failed")
	c := New()
	c.Register(serverSpy{name: "web", stopped: &stopped, start: func(context.Context) error {
		cancel()
		return errors.Join(ctx.Err(), failure)
	}})
	if err := c.Run(ctx); !errors.Is(err, failure) {
		t.Fatalf("Run error %v does not include %v", err, failure)
	}
}
