package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/mcp"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ratelimit"
)

// mcpPath is where AI assistants reach the learner's progress.
const mcpPath = "/mcp"

// Each learner's assistants may make mcpCallsPerWindow calls a minute.
const (
	mcpCallsPerWindow = 120
	mcpCallWindow     = time.Minute
	mcpLimiterKeys    = 10_000
)

const (
	defaultWeakItems = 10
	maxWeakItems     = 50
	defaultHistory   = 14
	maxHistory       = 90
)

// mcpInstructions takes the study language's English name.
const mcpInstructions = "Read-only view of one learner's %s study in nihon-go-fsrs, a spaced-repetition app. " +
	"Use get_today for what is due now, get_textbook_position for where they are in their textbook, " +
	"get_weak_items for what they keep getting wrong and get_study_history for recent days. " +
	"The tools cannot answer drills or change progress: suggest what to practise and let the learner do it in the app."

// mcpSuggestInstructions are added when the token may suggest cards.
const mcpSuggestInstructions = " If suggest_sentence_card is listed, use it only when the learner asks you to save a sentence to practise, " +
	"such as a corrected version of something they wrote. It adds nothing to their drills: the learner adds or dismisses each suggestion in the app."

type (
	mcpUserKey   struct{}
	mcpSourceKey struct{}
)

// mcpUserID is the learner whose token authenticated the call.
func mcpUserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(mcpUserKey{}).(int64)
	return id, ok
}

// mcpSource names the assistant that made the call: the name of its token,
// which is the app's own name for a token it got by signing in.
func mcpSource(ctx context.Context) string {
	name, _ := ctx.Value(mcpSourceKey{}).(string)
	return name
}

// tokenAuthenticator lets a request in when its token is live, grants
// progress:read and belongs to a learner who may still sign in. The
// account is checked on every request, so taking a learner off the allowlist or
// suspending them cuts their assistants off at once.
type tokenAuthenticator struct {
	tokens *accesstoken.Service
	access *access.Service
	limit  *ratelimit.Limiter
}

func (a tokenAuthenticator) Authenticate(ctx context.Context, secret string) (context.Context, error) {
	now := time.Now()
	token, err := a.tokens.Verify(ctx, secret, now)
	switch {
	case errors.Is(err, accesstoken.ErrInvalid):
		return nil, mcp.ErrInvalidToken
	case err != nil:
		return nil, err
	}
	if token.UserID < 0 || !a.access.Allowed(ctx, token.UserID) {
		return nil, mcp.ErrInvalidToken
	}
	if !accesstoken.HasScope(token.Scope, domain.ScopeProgressRead) {
		return nil, mcp.ErrInsufficientScope
	}
	if !a.limit.Allow(strconv.FormatInt(token.UserID, 10), now) {
		return nil, mcp.ErrRateLimited
	}
	ctx = context.WithValue(ctx, mcpUserKey{}, token.UserID)
	ctx = context.WithValue(ctx, mcpSourceKey{}, token.Name)
	return mcp.GrantScope(ctx, token.Scope), nil
}

// newProgressMCP builds the endpoint AI assistants read progress from.
func newProgressMCP(h *Handler) (*mcp.Server, error) {
	var resourceMetadata string
	if h.oauth != nil {
		resourceMetadata = h.oauth.resourceMetadataURL()
	}
	tools := progressTools(h, practice.NewDigester(h.scheduler, h.catalog.Words, domain.All))
	instructions := fmt.Sprintf(mcpInstructions, h.language.Name)
	if h.cardSuggestions != nil {
		tools = append(tools, suggestCardTool(h))
		instructions += mcpSuggestInstructions
	}
	server, err := mcp.New(mcp.Config{
		Name:         "nihon-go-fsrs",
		Version:      observability.BuildVersion(),
		Instructions: instructions,
		Auth: tokenAuthenticator{
			tokens: h.accessTokens, access: h.access,
			limit: ratelimit.New(mcpCallsPerWindow, mcpCallWindow, mcpLimiterKeys),
		},
		Scope:            domain.ScopeProgressRead,
		ResourceMetadata: resourceMetadata,
		Tools:            tools,
	})
	if err != nil {
		return nil, fmt.Errorf("build progress mcp server: %w", err)
	}
	return server, nil
}

// progressTool wraps a tool body with the caller's learner and a reporter.
// The reporter is built per call over the handler's stores, which tests
// swap in place.
func progressTool(h *Handler, describer progress.Describer, run func(ctx context.Context, r *progress.Reporter, userID int64, args json.RawMessage) (any, error)) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, args json.RawMessage) (any, error) {
		userID, ok := mcpUserID(ctx)
		if !ok {
			return nil, errors.New("no learner on the request")
		}
		r, err := progress.NewReporter(progress.ReporterParams{Schedule: reportSchedule{h.scheduler, h}, Textbooks: h.textbooks(), Words: h.words, Describer: describer})
		if err != nil {
			return nil, err
		}
		return run(ctx, r, userID, args)
	}
}

func progressTools(h *Handler, describer progress.Describer) []mcp.Tool {
	kinds := make([]string, 0, len(h.drillKinds))
	for _, k := range h.drillKinds {
		kinds = append(kinds, string(k))
	}
	kindsJSON, _ := json.Marshal(kinds)
	return []mcp.Tool{
		{
			Name:        "get_today",
			Title:       "Today's study",
			Description: "What the learner has due today, by drill, plus their streak, today's answers and how many new items today may still bring in: newItemsPerDay plus extraNewItemsToday, which the learner added for today only, less newItemsToday. Days follow the learner's own time zone.",
			ReadOnly:    true,
			Call: progressTool(h, describer, func(ctx context.Context, r *progress.Reporter, userID int64, args json.RawMessage) (any, error) {
				if err := mcp.DecodeArgs(args, &struct{}{}); err != nil {
					return nil, err
				}
				today, err := r.Today(ctx, userID, h.learnerLocalTime(ctx, userID, time.Now()))
				if err != nil {
					return nil, err
				}
				return todayResult(today), nil
			}),
		},
		{
			Name:        "get_textbook_position",
			Title:       "Textbook position",
			Description: "Where the learner is in the textbook series they study from: volume, lesson, how many of that lesson's and the whole series' words they have learned, and the earliest lesson with words they have not met yet.",
			ReadOnly:    true,
			Call: progressTool(h, describer, func(ctx context.Context, r *progress.Reporter, userID int64, args json.RawMessage) (any, error) {
				if err := mcp.DecodeArgs(args, &struct{}{}); err != nil {
					return nil, err
				}
				position, ok, err := r.Position(ctx, userID)
				if err != nil {
					return nil, err
				}
				return positionResult(position, ok), nil
			}),
		},
		{
			Name:        "get_weak_items",
			Title:       "Weak items",
			Description: "The items of one drill the learner has got wrong most often, with their lifetime right and wrong answer counts.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{` +
				`"kind":{"type":"string","enum":` + string(kindsJSON) + `,"default":"vocab","description":"Which drill's items to list."},` +
				`"limit":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(maxWeakItems) + `,"default":` + strconv.Itoa(defaultWeakItems) + `}` +
				`},"additionalProperties":false}`),
			ReadOnly: true,
			Call: progressTool(h, describer, func(ctx context.Context, r *progress.Reporter, userID int64, args json.RawMessage) (any, error) {
				in := struct {
					Kind  string `json:"kind"`
					Limit int    `json:"limit"`
				}{Kind: string(domain.ItemVocab), Limit: defaultWeakItems}
				if err := mcp.DecodeArgs(args, &in); err != nil {
					return nil, err
				}
				if !slices.Contains(kinds, in.Kind) {
					return nil, &mcp.ToolError{Message: "kind must be one of " + string(kindsJSON)}
				}
				if in.Limit < 1 || in.Limit > maxWeakItems {
					return nil, &mcp.ToolError{Message: "limit must be between 1 and " + strconv.Itoa(maxWeakItems)}
				}
				items, err := r.Weak(ctx, userID, study.ItemKind(in.Kind), in.Limit)
				if err != nil {
					return nil, err
				}
				return weakResult(in.Kind, items), nil
			}),
		},
		{
			Name:        "get_study_history",
			Title:       "Study history",
			Description: "How many answers the learner gave, and how many were right, on each of their last days, oldest first.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{` +
				`"days":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(maxHistory) + `,"default":` + strconv.Itoa(defaultHistory) + `}` +
				`},"additionalProperties":false}`),
			ReadOnly: true,
			Call: progressTool(h, describer, func(ctx context.Context, r *progress.Reporter, userID int64, args json.RawMessage) (any, error) {
				in := struct {
					Days int `json:"days"`
				}{Days: defaultHistory}
				if err := mcp.DecodeArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Days < 1 || in.Days > maxHistory {
					return nil, &mcp.ToolError{Message: "days must be between 1 and " + strconv.Itoa(maxHistory)}
				}
				history, err := r.History(ctx, userID, h.learnerLocalTime(ctx, userID, time.Now()), in.Days)
				if err != nil {
					return nil, err
				}
				return historyResult(history), nil
			}),
		},
	}
}

type todayJSON struct {
	Day           string         `json:"day"`
	DueByDrill    map[string]int `json:"dueByDrill"`
	TotalDue      int            `json:"totalDue"`
	ShadowingDue  int            `json:"shadowingDue"`
	StreakDays    int            `json:"streakDays"`
	AnsweredToday int            `json:"answeredToday"`
	CorrectToday  int            `json:"correctToday"`
	NewPerDay     int            `json:"newItemsPerDay"`
	ExtraToday    int            `json:"extraNewItemsToday"`
	NewToday      int            `json:"newItemsToday"`
}

func todayResult(t progress.Today) todayJSON {
	due := make(map[string]int, len(t.Due))
	for kind, n := range t.Due {
		due[string(kind)] = n
	}
	return todayJSON{
		Day: t.Day, DueByDrill: due, TotalDue: t.TotalDue, ShadowingDue: t.ShadowDue, StreakDays: t.Streak,
		AnsweredToday: t.Answered, CorrectToday: t.Correct, NewPerDay: t.NewLimit, ExtraToday: t.ExtraToday, NewToday: t.Introduced,
	}
}

type wordCountsJSON struct {
	Total    int `json:"total"`
	Learned  int `json:"learned"`
	Learning int `json:"learning"`
	Unseen   int `json:"unseen"`
}

type lessonRefJSON struct {
	Course     string `json:"course"`
	Volume     int    `json:"volume"`
	Lesson     int    `json:"lesson"`
	Title      string `json:"title"`
	UnmetWords int    `json:"unmetWords"`
}

type positionJSON struct {
	HasTextbook bool   `json:"hasTextbook"`
	Note        string `json:"note,omitempty"`
	Series      string `json:"series,omitempty"`
	Volume      int    `json:"volume,omitempty"`
	Volumes     int    `json:"volumes,omitempty"`
	Course      string `json:"course,omitempty"`
	Lesson      int    `json:"lesson,omitempty"`
	LessonTitle string `json:"lessonTitle,omitempty"`
	Lessons     int    `json:"lessons,omitempty"`
	// LessonWords and SeriesWords split the words into learned (reviewed
	// well enough or marked known), learning and not seen yet.
	LessonWords *wordCountsJSON `json:"lessonWords,omitempty"`
	SeriesWords *wordCountsJSON `json:"seriesWords,omitempty"`
	FirstUnmet  *lessonRefJSON  `json:"firstLessonWithUnmetWords,omitempty"`
}

func positionResult(p progress.Position, ok bool) positionJSON {
	if !ok {
		return positionJSON{Note: "The learner has no textbook in focus; they study the built-in word lists."}
	}
	out := positionJSON{
		HasTextbook: true, Series: p.Series, Volume: p.Volume, Volumes: p.Volumes,
		Course: p.Course, Lesson: p.Lesson, LessonTitle: p.LessonTitle, Lessons: p.Lessons,
		LessonWords: wordCounts(p.LessonWords), SeriesWords: wordCounts(p.SeriesWords),
	}
	if u := p.FirstUnmet; u != nil {
		out.FirstUnmet = &lessonRefJSON{Course: u.Course, Volume: u.Volume, Lesson: u.Lesson, Title: u.Title, UnmetWords: u.Unmet}
	}
	return out
}

func wordCounts(c progress.WordCounts) *wordCountsJSON {
	return &wordCountsJSON{Total: c.Total, Learned: c.Learned, Learning: c.Learning, Unseen: c.Unseen}
}

type itemJSON struct {
	Text    string `json:"text"`
	Meaning string `json:"meaning,omitempty"`
	Correct int    `json:"correct"`
	Wrong   int    `json:"wrong"`
}

type weakJSON struct {
	Kind  string     `json:"kind"`
	Items []itemJSON `json:"items"`
}

func weakResult(kind string, items []progress.Item) weakJSON {
	out := weakJSON{Kind: kind, Items: make([]itemJSON, 0, len(items))}
	for _, it := range items {
		out.Items = append(out.Items, itemJSON{Text: it.Text, Meaning: it.Meaning, Correct: it.Correct, Wrong: it.Wrong})
	}
	return out
}

type dayJSON struct {
	Day      string `json:"day"`
	Answered int    `json:"answered"`
	Correct  int    `json:"correct"`
}

type historyJSON struct {
	Days []dayJSON `json:"days"`
}

func historyResult(history []study.DailyAnswerCount) historyJSON {
	out := historyJSON{Days: make([]dayJSON, 0, len(history))}
	for _, d := range history {
		out.Days = append(out.Days, dayJSON{Day: d.Day, Answered: d.Total, Correct: d.Correct})
	}
	return out
}
