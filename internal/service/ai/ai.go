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

const LiveReview domain.AIFeature = "live_review"

const callsAtOnce = 2

type hourly struct{ learner, server int }

var hourlyLimits = map[domain.AIFeature]hourly{
	domain.AIReading:   {20, 60},
	domain.AIPronounce: {60, 200},
	domain.AIExplain:   {30, 90},
	domain.AIMnemonic:  {20, 60},
	domain.AIRolePlay:  {60, 180},
	domain.AIStory:     {20, 60},
	LiveReview:         {20, 60},
}

type Options struct {
	APIKey      string
	TextModel   string
	LiveModel   string
	Usage       domain.AIUsageStore
	DailyLimits map[domain.AIFeature]int
	Transport   http.RoundTripper
}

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

func (s *Service) Enabled() bool { return s != nil }

func (s *Service) Offers(feature domain.AIFeature) bool {
	return s != nil && s.dailyLimit(feature) > 0
}

func (s *Service) dailyLimit(feature domain.AIFeature) int {
	if limit, ok := s.limits[feature]; ok {
		return limit
	}
	return domain.DefaultAIDailyLimit(feature)
}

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

type LimitError struct {
	Reason     Reason
	Limit      int
	RetryAfter time.Duration
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("ai limit reached (reason %d), retry after %s", e.Reason, e.RetryAfter)
}

var ErrUsageUnavailable = errors.New("ai usage unavailable")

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

func (s *Service) Uses(ctx context.Context, call Call, feature domain.AIFeature) (int, error) {
	return s.usage.AIUses(ctx, call.UserID, feature, call.Now.Format(time.DateOnly))
}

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
		if err := s.usage.ReleaseAIUse(context.WithoutCancel(ctx), call.UserID, feature, day); err != nil {
			slog.WarnContext(ctx, "failed to release ai use", "error", err, "feature", feature)
		}
	}, nil
}
