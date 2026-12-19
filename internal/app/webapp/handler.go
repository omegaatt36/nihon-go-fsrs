package webapp

import (
	"fmt"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// Handler implements the Mini App HTTP routes.
type Handler struct {
	quiz          *practice.Quiz
	wordQuiz      *practice.WordQuiz
	verbQuiz      *practice.VerbQuiz
	adjectiveQuiz *practice.AdjectiveQuiz
	particleQuiz  *practice.ParticleQuiz
	clozeQuiz     *practice.ClozeQuiz
	kanjiQuiz     *practice.KanjiQuiz
	// mockExams is nil without a vocabulary quiz; mockKey signs exam tokens
	// and is new at every start, so a restart voids exams in progress.
	mockExams *practice.MockExamBuilder
	mockKey   []byte
	// explainKey seals explain tickets; like mockKey it is new at every start.
	explainKey   []byte
	scheduler    *practice.Scheduler
	botToken     string
	allowlist    *Allowlist
	adminID      int64
	devMode      bool
	sessions     *SessionStore
	otp          *otp.Store
	codeSignIn   bool
	localUserID  int64
	audio        *audioHandler
	adminStatus  AdminReminderStatusSource
	adminTrigger AdminReminderTrigger
	// reminderSettings persists per-user reminder preferences; nil disables
	// saving (GET still renders the defaults).
	reminderSettings domain.ReminderSettingsStore
	// preferences stores the browser-owned drill settings and study prefs;
	// nil keeps the frontend local-only and the due queue on choice answers.
	preferences domain.LearnerPreferencesStore
	// live is nil unless a Gemini API key is configured; the route then stays unregistered.
	live         *liveEndpoint
	liveSessions domain.LiveSessionStore
	liveReviews  domain.LiveReviewStore
	missions     MissionHistory
	courses      domain.CourseStore
	corrections  domain.CorrectionStore
	// cardSuggestions keeps the cards AI assistants suggest; nil unless
	// corrections is set too, as an added suggestion becomes a correction.
	cardSuggestions domain.CardSuggestionStore
	lessonChecks    domain.LessonCheckStore
	// accessTokens is nil unless AI assistants may read progress; the agents
	// page stays unregistered then.
	accessTokens *accesstoken.Service
	// mcp serves progress to AI assistants at /mcp; nil while accessTokens is.
	mcp http.Handler
	// oauth lets AI apps sign in for the learner; nil unless a public URL
	// is configured with the MCP endpoint.
	oauth   *oauthServer
	catalog *domain.Catalog
	// language is what this deployment teaches; the bootstrap response
	// carries it to the web app.
	language domain.StudyLanguage
	reading  *reading.Reader
	// packFiles and packAttribution feed the about page.
	packFiles            []string
	packAttribution      string
	audioPackFiles       []string
	audioPackAttribution string
	audioPackClips       int
	readingIdx           *readingCatalogIndex
	readingTutor         *readingTutor
	aiUsage              domain.AIUsageStore
	mnemonics            domain.WordMnemonicStore
	// aiLimits holds the deployment's daily quotas; a missing feature uses
	// domain.DefaultAIDailyLimit.
	aiLimits map[domain.AIFeature]int

	guestLimit        *rateLimiter
	trustForwardedFor bool

	// Pool-key caches are built once at boot; membership never changes, so reads need no lock.
	// Vocab and verb keys are disjoint and share one set; particle keys overlap and keep their own.
	kanaPoolKeys      map[domain.KanaSet][]string
	vocabPoolKeys     map[domain.WordSet][]string
	verbPoolKeys      map[domain.WordSet][]string
	adjectivePoolKeys map[domain.WordSet][]string
	particlePoolKeys  map[domain.WordSet][]string
	clozePoolKeys     map[domain.WordSet][]string
	// clozeKeys indexes every cloze sentence for the cloze drill's askable check.
	clozeKeys     map[string]struct{}
	kanjiPoolKeys map[domain.WordSet][]string

	// dueResolves reports whether some pool still contains the item; it filters stale due
	// rows on read and unknown (forged) keys on write.
	dueResolves func(practice.DueItem) bool
}

var (
	allKanaSets = []domain.KanaSet{domain.SetSeion, domain.SetDakuon, domain.SetYoon, domain.SetGaikoku, domain.SetAll}
	allWordSets = []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetN3, domain.SetN2, domain.SetN1, domain.SetAllWords}
)

// Params wires the Handler dependencies. Drill fields are optional; a nil drill
// disables that drill. Sessions is required and validated in newHandler.
type Params struct {
	Quiz          *practice.Quiz
	WordQuiz      *practice.WordQuiz
	VerbQuiz      *practice.VerbQuiz
	AdjectiveQuiz *practice.AdjectiveQuiz
	ParticleQuiz  *practice.ParticleQuiz
	ClozeQuiz     *practice.ClozeQuiz
	KanjiQuiz     *practice.KanjiQuiz
	Scheduler     *practice.Scheduler
	BotToken      string
	Allowlist     *Allowlist
	DevMode       bool
	AudioDir      string
	// Sessions is required; NewServer builds it from SessionRepo when left nil.
	Sessions    *SessionStore
	SessionRepo SessionRepository
	// TrustForwardedFor keys rate limits on X-Forwarded-For; enable only behind a reverse proxy.
	TrustForwardedFor bool
	OTP               *otp.Store
	// CodeSignIn says a login code can be obtained (from the bot or the dev
	// console), so the sign-in page offers the code form.
	CodeSignIn bool
	// LocalUserID signs every visitor into this account with one tap; 0 turns
	// it off. Anyone who can reach the server gets in, so pair it with a
	// localhost-only listen address or a sign-in in front of the app.
	LocalUserID     int64
	AdminTelegramID int64
	// AdminReminder status/trigger are optional; nil disables that side of the
	// admin page (e.g. reminders off while the feature flag is set).
	AdminReminderStatus  AdminReminderStatusSource
	AdminReminderTrigger AdminReminderTrigger
	// ReminderSettings persists per-user reminder preferences; nil disables the settings page.
	ReminderSettings domain.ReminderSettingsStore
	// LearnerPreferences persists drill settings and study prefs so they
	// survive a device change; nil keeps them in browser storage only.
	LearnerPreferences domain.LearnerPreferencesStore
	// LiveSessions records Live conversations for prompt tuning; nil records nothing.
	LiveSessions domain.LiveSessionStore
	// MissionHistory tells today's plan whether a speaking mission was
	// practiced; nil leaves the mission step off the plan.
	MissionHistory MissionHistory
	// LiveReviews lets a Live conversation's vocabulary answers be written to
	// the schedule after the learner confirms them; nil turns that off.
	LiveReviews domain.LiveReviewStore
	// Courses stores learner-imported textbooks; nil turns the feature off.
	Courses domain.CourseStore
	// Corrections keeps the role-play corrections learners save for the
	// sentence drill; nil keeps none.
	Corrections domain.CorrectionStore
	// CardSuggestions keeps the sentence cards AI assistants suggest until
	// the learner adds or dismisses them; nil, or nil Corrections, lets no
	// assistant suggest cards.
	CardSuggestions domain.CardSuggestionStore
	// LessonChecks keeps each learner's best end-of-lesson check; nil turns
	// the check off.
	LessonChecks domain.LessonCheckStore
	// Language is what this deployment teaches; nil means domain.Japanese.
	// A language that is given must be complete, so a partial one is an
	// error rather than a quiet fallback to Japanese.
	Language *domain.StudyLanguage
	// Catalog supplies vocabulary, cloze sentences, kana audio mapping, and
	// textbook grammar rules. Nil defaults to domain.DefaultCatalog().
	Catalog *domain.Catalog
	// ReadingSources appends optional RSS reading sources to the built-in ones.
	ReadingSources []reading.Source
	// DataPackFiles and DataPackAttribution describe the loaded data pack for
	// the about page; both are empty when the app runs on built-in content.
	DataPackFiles       []string
	DataPackAttribution string
	// AudioPackFiles, AudioPackAttribution, and AudioPackClips describe the
	// loaded audio-manifest pack for the about page.
	AudioPackFiles       []string
	AudioPackAttribution string
	AudioPackClips       int
	// GeminiAPIKey enables the AI features; empty keeps all of them off.
	GeminiAPIKey string
	// GeminiLiveModel is the Live API model id, without the "models/" prefix.
	GeminiLiveModel string
	// GeminiTextModel answers every text request: reading questions, answer
	// explanations, word memory aids and pronunciation transcription.
	GeminiTextModel string
	// AIUsage counts each learner's daily AI calls; required with GeminiAPIKey.
	AIUsage domain.AIUsageStore
	// AIDailyLimits caps each learner's calls per feature and local day; 0
	// turns a feature off, and a missing feature uses its default.
	AIDailyLimits map[domain.AIFeature]int
	// WordMnemonics keeps the memory aids learners asked for; nil keeps none,
	// so every visit has to ask again.
	WordMnemonics domain.WordMnemonicStore
	// AccessTokens lets learners issue tokens that AI assistants read their
	// progress with; nil turns that off.
	AccessTokens *accesstoken.Service
	// OAuth lets AI apps such as Claude and ChatGPT sign in to read progress;
	// nil leaves personal tokens as the only way in. It needs AccessTokens
	// and PublicURL.
	OAuth *oauth.Service
	// PublicURL is the address learners and AI apps reach the server at,
	// such as https://nihongo.example.com; OAuth needs it.
	PublicURL string
	// OAuthClientHosts are the hosts whose client metadata documents may sign
	// in; empty uses DefaultOAuthClientHosts, and "*" allows any.
	OAuthClientHosts []string
}

func newHandler(p Params) (*Handler, error) {
	if p.Sessions == nil {
		return nil, fmt.Errorf("newHandler: sessions must not be nil")
	}
	if err := p.Allowlist.ValidateLocalUserID(p.LocalUserID); err != nil {
		return nil, err
	}
	if p.GeminiAPIKey != "" && p.AIUsage == nil {
		return nil, fmt.Errorf("newHandler: ai usage store must not be nil with a Gemini API key")
	}
	for feature, limit := range p.AIDailyLimits {
		if limit < 0 {
			return nil, fmt.Errorf("newHandler: daily limit for %s must not be negative", feature)
		}
	}
	language := domain.Japanese
	if p.Language != nil {
		language = *p.Language
	}
	if err := language.Validate(); err != nil {
		return nil, fmt.Errorf("newHandler: %w", err)
	}
	kanaPoolKeys := make(map[domain.KanaSet][]string, len(allKanaSets))
	if p.Quiz != nil {
		for _, set := range allKanaSets {
			kanaPoolKeys[set] = p.Quiz.PoolKeys(set)
		}
	}
	vocabPoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.WordQuiz != nil {
		for _, set := range allWordSets {
			vocabPoolKeys[set] = p.WordQuiz.PoolKeys(set)
		}
	}
	verbPoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.VerbQuiz != nil {
		for _, set := range allWordSets {
			verbPoolKeys[set] = p.VerbQuiz.PoolKeys(set)
		}
	}
	adjectivePoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.AdjectiveQuiz != nil {
		for _, set := range allWordSets {
			adjectivePoolKeys[set] = p.AdjectiveQuiz.PoolKeys(set)
		}
	}

	particlePoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.ParticleQuiz != nil {
		for _, set := range allWordSets {
			particlePoolKeys[set] = p.ParticleQuiz.PoolKeys(set)
		}
	}

	clozePoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.ClozeQuiz != nil {
		for _, set := range allWordSets {
			clozePoolKeys[set] = p.ClozeQuiz.PoolKeys(set)
		}
	}

	kanjiPoolKeys := make(map[domain.WordSet][]string, len(allWordSets))
	if p.KanjiQuiz != nil {
		for _, set := range allWordSets {
			kanjiPoolKeys[set] = p.KanjiQuiz.PoolKeys(set)
		}
	}

	cat := p.Catalog
	if cat == nil {
		cat = domain.DefaultCatalog()
	}

	var mockExams *practice.MockExamBuilder
	if p.WordQuiz != nil {
		mockExams = practice.NewMockExamBuilder(p.WordQuiz, p.ClozeQuiz, p.ParticleQuiz, cat.Kanji)
	}

	var live *liveEndpoint
	if p.GeminiAPIKey != "" {
		live = newLiveEndpoint(p.GeminiAPIKey, p.GeminiLiveModel, practice.NewDigester(p.Scheduler, cat.Words, domain.All))
	}

	h := &Handler{
		quiz:                 p.Quiz,
		wordQuiz:             p.WordQuiz,
		verbQuiz:             p.VerbQuiz,
		adjectiveQuiz:        p.AdjectiveQuiz,
		particleQuiz:         p.ParticleQuiz,
		clozeQuiz:            p.ClozeQuiz,
		kanjiQuiz:            p.KanjiQuiz,
		mockExams:            mockExams,
		mockKey:              newMockKey(),
		explainKey:           newMockKey(),
		scheduler:            p.Scheduler,
		botToken:             p.BotToken,
		allowlist:            p.Allowlist,
		adminID:              p.AdminTelegramID,
		devMode:              p.DevMode,
		sessions:             p.Sessions,
		otp:                  p.OTP,
		codeSignIn:           p.CodeSignIn,
		localUserID:          p.LocalUserID,
		audio:                newPrivateAudioHandler(p.AudioDir, !p.Allowlist.Unrestricted()),
		adminStatus:          p.AdminReminderStatus,
		adminTrigger:         p.AdminReminderTrigger,
		reminderSettings:     p.ReminderSettings,
		preferences:          p.LearnerPreferences,
		live:                 live,
		liveSessions:         p.LiveSessions,
		missions:             p.MissionHistory,
		liveReviews:          p.LiveReviews,
		courses:              p.Courses,
		corrections:          p.Corrections,
		lessonChecks:         p.LessonChecks,
		accessTokens:         p.AccessTokens,
		catalog:              cat,
		language:             language,
		reading:              reading.New(p.ReadingSources...),
		packFiles:            p.DataPackFiles,
		packAttribution:      p.DataPackAttribution,
		audioPackFiles:       p.AudioPackFiles,
		audioPackAttribution: p.AudioPackAttribution,
		audioPackClips:       p.AudioPackClips,
		readingIdx:           newReadingCatalogIndex(cat.Words),
		readingTutor:         newReadingTutor(p.GeminiAPIKey, p.GeminiTextModel),
		aiUsage:              p.AIUsage,
		aiLimits:             p.AIDailyLimits,
		mnemonics:            p.WordMnemonics,
		guestLimit:           newRateLimiter(guestMintsPerWindow, guestMintWindow, guestLimiterKeys),
		trustForwardedFor:    p.TrustForwardedFor,
		kanaPoolKeys:         kanaPoolKeys,
		vocabPoolKeys:        vocabPoolKeys,
		verbPoolKeys:         verbPoolKeys,
		adjectivePoolKeys:    adjectivePoolKeys,
		particlePoolKeys:     particlePoolKeys,
		clozePoolKeys:        clozePoolKeys,
		clozeKeys:            keySet(clozePoolKeys[domain.SetAllWords]),
		kanjiPoolKeys:        kanjiPoolKeys,
		dueResolves:          buildDueResolves(vocabPoolKeys[domain.SetAllWords], verbPoolKeys[domain.SetAllWords], adjectivePoolKeys[domain.SetAllWords], particlePoolKeys[domain.SetAllWords], kanjiPoolKeys[domain.SetAllWords]),
	}
	if p.Corrections != nil {
		h.cardSuggestions = p.CardSuggestions
	}
	if p.OAuth != nil {
		if p.AccessTokens == nil {
			return nil, fmt.Errorf("newHandler: oauth needs access tokens")
		}
		oauthServer, err := newOAuthServer(p.OAuth, p.PublicURL, p.OAuthClientHosts, p.TrustForwardedFor)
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

// buildDueResolves skips due rows whose item key no pool contains anymore, so stale
// rows never render stand-in questions. It is built once; pools never change after boot.
func buildDueResolves(vocabKeys, verbKeys, adjectiveKeys, particleKeys, kanjiKeys []string) func(practice.DueItem) bool {
	kana := make(map[string]struct{}, len(domain.All))
	for _, k := range domain.All {
		kana[k.ItemKey()] = struct{}{}
	}
	words := make(map[string]struct{}, len(vocabKeys))
	for _, key := range vocabKeys {
		words[key] = struct{}{}
	}
	verbs := make(map[string]struct{}, len(verbKeys))
	for _, key := range verbKeys {
		verbs[key] = struct{}{}
	}
	adjectives := make(map[string]struct{}, len(adjectiveKeys))
	for _, key := range adjectiveKeys {
		adjectives[key] = struct{}{}
	}
	particles := make(map[string]struct{}, len(particleKeys))
	for _, key := range particleKeys {
		particles[key] = struct{}{}
	}
	kanji := make(map[string]struct{}, len(kanjiKeys))
	for _, key := range kanjiKeys {
		kanji[key] = struct{}{}
	}
	return func(d practice.DueItem) bool {
		switch d.Kind {
		case domain.ItemKana:
			if _, ok := kana[d.ItemKey]; !ok {
				return false
			}
			// Loanword sounds are practised and recorded in katakana only; a hiragana
			// row for one is a leftover the hiragana pool can no longer ask.
			mode, _ := domain.ParseKanaProgressDirection(d.Direction)
			return mode == domain.ModeKatakana || !domain.IsLoanwordKey(d.ItemKey)
		case domain.ItemVocab:
			_, ok := words[d.ItemKey]
			return ok
		case domain.ItemVerb:
			_, ok := verbs[d.ItemKey]
			return ok
		case domain.ItemAdjective:
			_, ok := adjectives[d.ItemKey]
			return ok
		case domain.ItemParticle:
			_, ok := particles[d.ItemKey]
			return ok
		case domain.ItemCounter:
			_, ok := domain.CounterByKey(d.ItemKey)
			return ok
		case domain.ItemKanji:
			_, ok := kanji[d.ItemKey]
			return ok
		default:
			return false
		}
	}
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /ui/", h.serveFrontend)
	h.registerAPIRoutes(mux)
	if h.mcp != nil {
		mux.Handle(mcpPath, h.mcp)
	}
	h.registerOAuthRoutes(mux)
	mux.HandleFunc("GET /ui/health", h.handleHealth)
	mux.HandleFunc("GET /ui/static/audio/", h.serveAudio)
	serveFrontendAssets(mux)
}

// serveAudio serves clips from NIHONGO_AUDIO_DIR. When ALLOWED_TELEGRAM_IDS
// restricts who may sign in, the clips need a signed-in session too, so a
// deployment's audio is not open to anyone who guesses a path. An open
// deployment keeps serving them without one.
func (h *Handler) serveAudio(w http.ResponseWriter, r *http.Request) {
	if h.allowlist.Unrestricted() {
		h.audio.ServeHTTP(w, r)
		return
	}
	if _, ok := h.sessionUserID(r); !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	h.audio.ServeHTTP(w, r)
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
