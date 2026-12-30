// Package ai asks Gemini for a study app, within limits for each learner and for the server.
package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ratelimit"
)

const callsAtOnce = 2

type hourly struct{ learner, server int }

var ownFeatureHourly = hourly{20, 60}

var hourlyLimits = map[Feature]hourly{
	Reading:    {20, 60},
	Pronounce:  {60, 200},
	Explain:    {30, 90},
	Mnemonic:   {20, 60},
	RolePlay:   {60, 180},
	Story:      {20, 60},
	LiveReview: {20, 60},
}

// Options configures the service. An app adds a feature of its own by giving it a daily limit.
type Options struct {
	APIKey      string
	TextModel   string
	LiveModel   string
	Usage       UsageStore
	DailyLimits map[Feature]int
	Transport   http.RoundTripper
}

// Service asks the models. A nil Service offers nothing.
type Service struct {
	usage    UsageStore
	limits   map[Feature]int
	text     *textModel
	live     *liveTokens
	gate     liveGate
	answers  chan struct{}
	scorings chan struct{}
	learners map[Feature]*ratelimit.Limiter
	server   map[Feature]*ratelimit.Limiter
}

// New returns nil when no API key is set.
func New(o Options) (*Service, error) {
	for feature, limit := range o.DailyLimits {
		if limit < 0 {
			return nil, fmt.Errorf("daily limit for %s must not be negative", feature)
		}
	}
	if o.APIKey == "" {
		return nil, nil
	}
	if o.Usage == nil {
		return nil, errors.New("ai usage store must not be nil with a Gemini API key")
	}
	s := &Service{
		usage:    o.Usage,
		limits:   o.DailyLimits,
		text:     newTextModel(o.APIKey, o.TextModel, o.Transport),
		live:     newLiveTokens(o.APIKey, o.LiveModel, o.Transport),
		answers:  make(chan struct{}, callsAtOnce),
		scorings: make(chan struct{}, callsAtOnce),
		learners: make(map[Feature]*ratelimit.Limiter, len(hourlyLimits)),
		server:   make(map[Feature]*ratelimit.Limiter, len(hourlyLimits)),
	}
	limits := maps.Clone(hourlyLimits)
	for feature := range o.DailyLimits {
		if _, known := limits[feature]; !known && feature != Live {
			limits[feature] = ownFeatureHourly
		}
	}
	for feature, limit := range limits {
		s.learners[feature] = ratelimit.New(limit.learner, time.Hour, 256)
		s.server[feature] = ratelimit.New(limit.server, time.Hour, 1)
	}
	return s, nil
}

func (s *Service) Enabled() bool { return s != nil }

// Offers reports whether learners may use the feature at all.
func (s *Service) Offers(feature Feature) bool {
	return s != nil && s.dailyLimit(feature) > 0
}

func (s *Service) dailyLimit(feature Feature) int {
	if limit, ok := s.limits[feature]; ok {
		return limit
	}
	return DefaultDailyLimit(feature)
}

// Call says who asks. Now is in the learner's time zone, where their day ends.
type Call struct {
	UserID int64
	Now    time.Time
}

type Reason int

const (
	Busy Reason = iota
	Hourly
	Daily
	LiveBusy
)

// LimitError says which limit was reached and when to try again.
type LimitError struct {
	Reason     Reason
	Limit      int
	RetryAfter time.Duration
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("ai limit reached (reason %d), retry after %s", e.Reason, e.RetryAfter)
}

var ErrUsageUnavailable = errors.New("ai usage unavailable")

// Ask sends the prompt and gives the answer to read. A call that fails, or whose answer read
// refuses, does not count towards the daily limit.
func (s *Service) Ask(ctx context.Context, call Call, feature Feature, prompt Prompt, read func(answer string) error) error {
	learners, server := s.learners[feature], s.server[feature]
	if learners == nil {
		return fmt.Errorf("ai: %q is not a text feature", feature)
	}
	places, retry := s.answers, 20*time.Second
	if feature == Pronounce {
		places, retry = s.scorings, 10*time.Second
	}
	select {
	case places <- struct{}{}:
		defer func() { <-places }()
	default:
		return &LimitError{Reason: Busy, RetryAfter: retry}
	}
	if !learners.Allow(strconv.FormatInt(call.UserID, 10), call.Now) || !server.Allow("", call.Now) {
		return &LimitError{Reason: Hourly, RetryAfter: time.Hour}
	}
	release := func() {}
	if feature != LiveReview {
		var err error
		if release, err = s.reserveDaily(ctx, call, feature); err != nil {
			return err
		}
	}
	answer, err := s.text.generate(ctx, prompt)
	if err == nil {
		err = read(answer)
	}
	if err != nil {
		release()
	}
	return err
}

func (s *Service) Uses(ctx context.Context, call Call, feature Feature) (int, error) {
	return s.usage.AIUses(ctx, call.UserID, feature, call.Now.Format(time.DateOnly))
}

func (s *Service) reserveDaily(ctx context.Context, call Call, feature Feature) (release func(), err error) {
	limit := s.dailyLimit(feature)
	day := call.Now.Format(time.DateOnly)
	ok, err := s.usage.ReserveAIUse(ctx, call.UserID, feature, day, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: reserve %s: %w", ErrUsageUnavailable, feature, err)
	}
	if !ok {
		midnight := time.Date(call.Now.Year(), call.Now.Month(), call.Now.Day()+1, 0, 0, 0, 0, call.Now.Location())
		return nil, &LimitError{Reason: Daily, Limit: limit, RetryAfter: midnight.Sub(call.Now)}
	}
	return func() {
		if err := s.usage.ReleaseAIUse(context.WithoutCancel(ctx), call.UserID, feature, day); err != nil {
			slog.WarnContext(ctx, "failed to release ai use", "error", err, "feature", feature)
		}
	}, nil
}
