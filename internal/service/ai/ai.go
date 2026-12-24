// Package ai calls Gemini for the AI features and keeps every call within the
// server's limits. The callers write the prompts and read the answers.
package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ratelimit"
)

// LiveReview checks a finished Live conversation. It has no daily quota of
// its own: each conversation is checked once, and Live has one.
const LiveReview domain.AIFeature = "live_review"

// callsAtOnce is how many text requests may wait for the model together;
// scoring recordings has as many places of its own.
const callsAtOnce = 2

// hourly is how many calls of a feature one learner and all learners may make
// in an hour. The counts live in memory, so a restart clears them.
type hourly struct{ learner, server int }

// Outside Live, each feature lets a learner work through one long sitting:
// role-play takes a call per line, and a scene has up to twelve.
var hourlyLimits = map[domain.AIFeature]hourly{
	domain.AIReading:   {20, 60},
	domain.AIPronounce: {60, 200},
	domain.AIExplain:   {30, 90},
	domain.AIMnemonic:  {20, 60},
	domain.AIRolePlay:  {60, 180},
	domain.AIStory:     {20, 60},
	LiveReview:         {20, 60},
}

// Options configure a Service.
type Options struct {
	// APIKey is the Gemini API key; empty turns every AI feature off.
	APIKey string
	// TextModel answers every text request; empty uses the default.
	TextModel string
	// LiveModel is the Live API model id, without the "models/" prefix; empty
	// uses the default.
	LiveModel string
	// Usage counts each learner's daily calls; required with APIKey.
	Usage domain.AIUsageStore
	// DailyLimits caps each learner's calls per feature and local day; 0 turns
	// a feature off, and a missing feature uses its default.
	DailyLimits map[domain.AIFeature]int
	// Transport sends the requests; nil uses http.DefaultTransport.
	Transport http.RoundTripper
}

// Service runs AI calls. A nil Service has every feature turned off.
type Service struct {
	usage    domain.AIUsageStore
	limits   map[domain.AIFeature]int
	text     *textModel
	live     *liveTokens
	gate     liveGate
	answers  chan struct{}
	scorings chan struct{}
	learners map[domain.AIFeature]*ratelimit.Limiter
	server   map[domain.AIFeature]*ratelimit.Limiter
}

// New returns nil without an API key, once the limits have been checked.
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
		learners: make(map[domain.AIFeature]*ratelimit.Limiter, len(hourlyLimits)),
		server:   make(map[domain.AIFeature]*ratelimit.Limiter, len(hourlyLimits)),
	}
	for feature, limit := range hourlyLimits {
		s.learners[feature] = ratelimit.New(limit.learner, time.Hour, 256)
		s.server[feature] = ratelimit.New(limit.server, time.Hour, 1)
	}
	return s, nil
}

// Enabled reports whether the server has an API key.
func (s *Service) Enabled() bool { return s != nil }

// Offers reports whether feature is on: the server has an API key and the
// feature's daily limit is not 0.
func (s *Service) Offers(feature domain.AIFeature) bool {
	return s != nil && s.dailyLimit(feature) > 0
}

func (s *Service) dailyLimit(feature domain.AIFeature) int {
	if limit, ok := s.limits[feature]; ok {
		return limit
	}
	return domain.DefaultAIDailyLimit(feature)
}

// Call says who makes a call and when.
type Call struct {
	UserID int64
	// Now is in the learner's time zone, whose midnight ends the daily quota.
	Now time.Time
}

// Reason says which limit refused a call.
type Reason int

const (
	// Busy means the model is answering as many others as it may.
	Busy Reason = iota
	// Hourly means the learner or the server used up this hour's calls.
	Hourly
	// Daily means the learner used up today's quota.
	Daily
	// LiveBusy means no Live conversation may start yet.
	LiveBusy
)

// LimitError reports a call refused by a limit before it reached the model.
type LimitError struct {
	Reason Reason
	// Limit is the daily quota that is used up, for Daily.
	Limit int
	// RetryAfter is how long until the call may work.
	RetryAfter time.Duration
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("ai limit reached (reason %d), retry after %s", e.Reason, e.RetryAfter)
}

// ErrUsageUnavailable reports that the daily quota could not be read, so the
// call was not made.
var ErrUsageUnavailable = errors.New("ai usage unavailable")

// Ask sends prompt to the text model and hands the answer to read. The error
// is a LimitError or ErrUsageUnavailable when the call was not made. A call
// that fails, read's error included, does not count against the daily quota.
func (s *Service) Ask(ctx context.Context, call Call, feature domain.AIFeature, prompt Prompt, read func(answer string) error) error {
	places, retry := s.answers, 20*time.Second
	if feature == domain.AIPronounce {
		places, retry = s.scorings, 10*time.Second
	}
	select {
	case places <- struct{}{}:
		defer func() { <-places }()
	default:
		return &LimitError{Reason: Busy, RetryAfter: retry}
	}
	if !s.learners[feature].Allow(strconv.FormatInt(call.UserID, 10), call.Now) || !s.server[feature].Allow("", call.Now) {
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

// Uses counts the calls of feature the learner made on call's day.
func (s *Service) Uses(ctx context.Context, call Call, feature domain.AIFeature) (int, error) {
	return s.usage.AIUses(ctx, call.UserID, feature, call.Now.Format(time.DateOnly))
}

// reserveDaily takes one call from the learner's quota for the day; release
// gives it back.
func (s *Service) reserveDaily(ctx context.Context, call Call, feature domain.AIFeature) (release func(), err error) {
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
		// ctx may already be cancelled when the model call failed.
		if err := s.usage.ReleaseAIUse(context.WithoutCancel(ctx), call.UserID, feature, day); err != nil {
			slog.WarnContext(ctx, "failed to release ai use", "error", err, "feature", feature)
		}
	}, nil
}
