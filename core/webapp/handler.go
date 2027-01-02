// Package webapp is the web side of a study app: the pages, sign-in, drills over courses,
// progress, AI features and access for AI assistants. An app gives NewServer its store, scheduler
// and language.
package webapp

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/core/observability"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/ratelimit"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

// Handler answers the requests. NewServer makes it.
type Handler struct {
	explainTickets       *webpart.Sealer
	scheduler            *practice.Scheduler
	botToken             string
	access               *access.Service
	adminID              int64
	devMode              bool
	sessions             *SessionStore
	cookieName           string
	otp                  *otp.Store
	botSignIn            bool
	external             *ExternalSignIn
	identities           IdentityRepository
	localUserID          int64
	listedAccounts       int
	audio                *audioHandler
	adminStatus          AdminReminderStatusSource
	adminTrigger         AdminReminderTrigger
	reminderSettings     learner.ReminderSettingsStore
	push                 PushNotifier
	preferences          learner.PreferencesStore
	ai                   *ai.Service
	digester             *practice.Digester
	courseDigest         *practice.DigestOptions
	liveSessions         live.SessionStore
	liveReviews          live.ReviewStore
	missions             MissionHistory
	courses              course.Store
	ownWords             course.OwnWords
	corrections          learner.CorrectionStore
	cardSuggestions      learner.CardSuggestionStore
	lessonChecks         learner.LessonCheckStore
	milestones           learner.MilestoneStore
	mnemonics            learner.MnemonicStore
	mistakes             learner.MistakeStore
	accessTokens         *accesstoken.Service
	mcp                  http.Handler
	oauth                *oauthServer
	textbook             webpart.Textbook
	contents             webpart.Contents
	speech               webpart.Speech
	wordKind             study.ItemKind
	scenes               []roleplay.Scenario
	keyText              func(key string) string
	mistakePattern       func(learner.Mistake) (webpart.MistakePattern, bool)
	lessonDrills         []webpart.Drill
	sentenceKinds        []study.ItemKind
	language             language.Language
	appName              string
	drills               map[study.ItemKind]webpart.Drill
	drillKinds           []study.ItemKind
	drillViews           []offeredDrillView
	words                progress.CourseWords
	packFiles            []string
	packAttribution      string
	audioPackFiles       []string
	audioPackAttribution string
	audioPackClips       int

	guestLimit *ratelimit.Limiter
	codeLimit  *ratelimit.Limiter
	joinLimit  *ratelimit.Limiter
	proxies    Proxies

	wordLevels   []webpart.WordLevel
	pages        []webpart.Page
	pronounce    func(w http.ResponseWriter, r *http.Request, userID int64)
	choiceLabels map[string]any
	kana         []map[string]string
	dictionary   webpart.Dictionary
	credits      []webpart.Credit
	feeds        []webpart.Credit
	shadowing    func(ctx context.Context, userID int64, now time.Time, done map[string]bool) webpart.ShadowRound
	courseShadow bool
	readable     func(ctx context.Context, userID int64, known progress.Words) []webpart.ReadablePassage
}

// Params is everything a study app gives its web app. Scheduler, Language, Allowlist, SessionRepo
// and at least one drill are needed; a feature whose field is empty is off.
type Params struct {
	Metrics   *observability.Metrics
	Scheduler *practice.Scheduler
	BotToken  string
	// Allowlist names who may sign in, and Access adds the accounts an admin approved.
	Allowlist *Allowlist
	Access    *access.Service
	DevMode   bool
	AudioDir  string
	Sessions  *SessionStore
	// SessionRepo keeps sign-ins. An app that made a SessionStore of its own passes it in Sessions
	// instead.
	SessionRepo SessionRepository
	// SessionCookieName keeps two study apps on one host name apart.
	SessionCookieName string
	Proxies           Proxies
	External          *ExternalSignIn
	Identities        IdentityRepository
	OTP               *otp.Store
	BotSignIn         bool
	// LocalUserID signs every visitor in as this account, for a server on your own machine.
	LocalUserID          int64
	AdminUserID          int64
	AdminReminderStatus  AdminReminderStatusSource
	AdminReminderTrigger AdminReminderTrigger
	ReminderSettings     learner.ReminderSettingsStore
	Push                 PushNotifier
	LearnerPreferences   learner.PreferencesStore
	LiveSessions         live.SessionStore
	MissionHistory       MissionHistory
	LiveReviews          live.ReviewStore
	Courses              course.Store
	Corrections          learner.CorrectionStore
	CardSuggestions      learner.CardSuggestionStore
	LessonChecks         learner.LessonCheckStore
	Mistakes             learner.MistakeStore
	Milestones           learner.MilestoneStore
	// Mnemonics keeps the AI memory aids for the words of a course. An app with a word list of its
	// own brings a page for them instead.
	Mnemonics learner.MnemonicStore
	Language  language.Language
	// LanguageParts returns the drills, pages and rules only this language has.
	LanguageParts func(webpart.Host) webpart.Parts
	// Drills are the drills to offer, in order, from the course's and the language's own.
	Drills []study.ItemKind
	// ChoiceDrills are drills the app brings as data.
	ChoiceDrills         []drill.ChoiceDrill
	DataPackFiles        []string
	DataPackAttribution  string
	AudioPackFiles       []string
	AudioPackAttribution string
	AudioPackClips       int
	AI                   *ai.Service
	AccessTokens         *accesstoken.Service
	OAuth                *oauth.Service
	// PublicURL is the address learners open. Sign-in for AI assistants and outside accounts needs
	// it.
	PublicURL        string
	OAuthClientHosts []string
	// AppName is the name on the pages and in the browser tab.
	AppName string
}

func newHandler(p Params) (*Handler, error) {
	if p.Sessions == nil {
		return nil, fmt.Errorf("newHandler: sessions must not be nil")
	}
	if p.SessionCookieName == "" {
		p.SessionCookieName = sessionCookieName
	}
	if err := (&http.Cookie{Name: p.SessionCookieName}).Valid(); err != nil {
		return nil, fmt.Errorf("validate session cookie: %w", err)
	}
	if err := p.Allowlist.ValidateLocalUserID(p.LocalUserID); err != nil {
		return nil, err
	}
	if p.Access == nil {
		var err error
		if p.Access, err = access.New(access.Options{Allowlist: p.Allowlist, AdminID: p.AdminUserID}); err != nil {
			return nil, fmt.Errorf("newHandler: %w", err)
		}
	}
	if p.Access.RequestsOpen() {
		switch {
		case p.External == nil:
			return nil, fmt.Errorf("join requests need OIDC_CLIENT_ID: people ask with their Google or other outside account")
		case p.LocalUserID != 0:
			return nil, fmt.Errorf("join requests cannot be combined with LOCAL_USER_ID, which signs every visitor in")
		}
	}
	if err := p.Language.Validate(); err != nil {
		return nil, fmt.Errorf("newHandler: %w", err)
	}

	h := &Handler{
		explainTickets:       webpart.NewSealer("explain-ticket"),
		scheduler:            p.Scheduler,
		botToken:             p.BotToken,
		access:               p.Access,
		adminID:              p.AdminUserID,
		devMode:              p.DevMode,
		sessions:             p.Sessions,
		cookieName:           p.SessionCookieName,
		otp:                  p.OTP,
		botSignIn:            p.BotSignIn,
		external:             p.External,
		identities:           p.Identities,
		localUserID:          p.LocalUserID,
		listedAccounts:       p.Allowlist.Size(),
		audio:                newPrivateAudioHandler(p.AudioDir, !p.Access.Unrestricted()),
		adminStatus:          p.AdminReminderStatus,
		adminTrigger:         p.AdminReminderTrigger,
		appName:              cmp.Or(p.AppName, defaultAppName),
		reminderSettings:     p.ReminderSettings,
		push:                 p.Push,
		preferences:          p.LearnerPreferences,
		ai:                   p.AI,
		liveSessions:         p.LiveSessions,
		missions:             p.MissionHistory,
		liveReviews:          p.LiveReviews,
		corrections:          p.Corrections,
		lessonChecks:         p.LessonChecks,
		mistakes:             p.Mistakes,
		milestones:           p.Milestones,
		mnemonics:            p.Mnemonics,
		accessTokens:         p.AccessTokens,
		language:             p.Language,
		packFiles:            p.DataPackFiles,
		packAttribution:      p.DataPackAttribution,
		audioPackFiles:       p.AudioPackFiles,
		audioPackAttribution: p.AudioPackAttribution,
		audioPackClips:       p.AudioPackClips,
		codeLimit:            ratelimit.New(codeTriesPerWindow, codeTryWindow, guestLimiterKeys),
		guestLimit:           ratelimit.New(guestMintsPerWindow, guestMintWindow, guestLimiterKeys),
		joinLimit:            ratelimit.New(joinsPerWindow, joinWindow, guestLimiterKeys),
		proxies:              p.Proxies,
	}
	if p.Courses != nil {
		h.courses, h.ownWords = course.Textbooks(p.Courses), course.OwnWords{Store: p.Courses}
	}
	var parts webpart.Parts
	if p.LanguageParts != nil {
		parts = p.LanguageParts(languageHost{h})
	}
	h.wordLevels, h.pages, h.dictionary = parts.WordLevels, parts.Pages, parts.Dictionary
	h.shadowing, h.readable, h.pronounce = parts.Shadowing, parts.Readable, parts.Pronounce
	if h.shadowing == nil && h.courses != nil {
		h.shadowing, h.courseShadow = h.courseShadowRound, true
	}
	h.choiceLabels, h.kana = parts.Labels, parts.Kana
	h.textbook, h.contents = parts.Textbook.WithDefaults(), parts.Contents
	h.speech = parts.Speech.WithDefaults()
	h.keyText, h.mistakePattern = parts.KeyText, parts.Mistake
	if h.keyText == nil {
		h.keyText = func(key string) string { return key }
	}
	h.credits, h.feeds = append(slices.Clone(builtinCredits), parts.Credits...), parts.Feeds
	offer, err := h.newDrillOffer(append(h.courseDrills(), parts.Drills...), p.Drills, p.ChoiceDrills)
	if err != nil {
		return nil, fmt.Errorf("newHandler: %w", err)
	}
	h.drills, h.drillKinds, h.drillViews, h.words = offer.drills, offer.kinds, offer.views, offer.words
	for _, kind := range h.drillKinds {
		d := h.drills[kind]
		if d.Lesson.Keys != nil {
			h.lessonDrills = append(h.lessonDrills, d)
		}
		if d.OfSentences {
			h.sentenceKinds = append(h.sentenceKinds, kind)
		}
	}
	h.scenes = parts.Scenes
	if h.scenes == nil {
		h.scenes = roleplay.Scenarios()
	}
	if err := roleplay.CheckScenarios(h.scenes, h.language.LearnerLanguages); err != nil {
		return nil, fmt.Errorf("newHandler: %w", err)
	}
	digest := digestOptions(parts.Digest, h.scenes)
	if digest.WordKind == "" && h.words.Kind == drill.KindLessonWord {
		digest.WordKind, digest.WordDirections = drill.KindLessonWord, []string{drill.LessonWordRecall, drill.LessonWordListening}
		digest.Describe = func(kind study.ItemKind, key string) (string, bool) { return key, kind == drill.KindSentence }
		h.courseDigest = &digest
	}
	h.digester, h.wordKind = practice.NewDigester(p.Scheduler, digest), digest.WordKind
	if p.Corrections != nil {
		h.cardSuggestions = p.CardSuggestions
	}
	if p.OAuth != nil {
		if p.AccessTokens == nil {
			return nil, fmt.Errorf("newHandler: oauth needs access tokens")
		}
		oauthServer, err := newOAuthServer(p.OAuth, p.PublicURL, p.OAuthClientHosts, p.Proxies, h.appName)
		if err != nil {
			return nil, fmt.Errorf("newHandler: %w", err)
		}
		oauthServer.suggest = h.cardSuggestions != nil
		h.oauth = oauthServer
	}
	if h.accessTokens != nil {
		server, err := newProgressMCP(h)
		if err != nil {
			return nil, err
		}
		h.mcp = server
	}
	return h, nil
}

type router interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

func (h *Handler) registerRoutes(mux router) {
	mux.HandleFunc("GET /ui/", h.serveFrontend)
	h.registerAPIRoutes(mux)
	if h.mcp != nil {
		mux.Handle(mcpPath, h.mcp)
	}
	h.registerOAuthRoutes(mux)
	mux.HandleFunc("GET /ui/health", h.handleHealth)
	mux.HandleFunc("GET /ui/static/audio/", h.serveAudio)
	serveFrontendAssets(mux)
	mux.HandleFunc("GET /ui/manifest.webmanifest", h.serveManifest)
}

func (h *Handler) serveAudio(w http.ResponseWriter, r *http.Request) {
	if h.access.Unrestricted() {
		h.audio.ServeHTTP(w, r)
		return
	}
	userID, ok := h.sessionUserID(r)
	status := http.StatusOK
	switch {
	case !ok:
		status = http.StatusUnauthorized
	case !h.access.Rights(r.Context(), userID).Audio:
		status = http.StatusForbidden
	}
	if status != http.StatusOK {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, http.StatusText(status), status)
		return
	}
	h.audio.ServeHTTP(w, r)
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
