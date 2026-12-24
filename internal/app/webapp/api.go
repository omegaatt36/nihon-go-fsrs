package webapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type apiView struct {
	View string `json:"view"`
	Data any    `json:"data"`
}

// render writes the {view, data} envelope the frontend renders.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, name string, data any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch view := data.(type) {
	case reminderSettingsView:
		if view.status != 0 {
			w.WriteHeader(view.status)
		}
	case devicesView:
		if view.status != 0 {
			w.WriteHeader(view.status)
		}
	case agentsView:
		if view.status != 0 {
			w.WriteHeader(view.status)
		}
	case coursesView:
		if view.status != 0 {
			w.WriteHeader(view.status)
		}
	case adminView:
		switch {
		case view.status != 0:
			w.WriteHeader(view.status)
		case view.StatusError != "" || view.TriggerError != "":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}

	return json.NewEncoder(w).Encode(apiView{View: name, Data: data})
}

func (h *Handler) registerAPIRoutes(mux router) {
	mux.HandleFunc("GET /ui/api/bootstrap", h.handleBootstrap)
	mux.HandleFunc("POST /ui/api/auth", h.handleAuth)
	mux.HandleFunc("POST /ui/api/auth/otp", h.handleOTP)
	mux.HandleFunc("POST /ui/api/auth/sign-out", h.handleSignOut)
	if h.external != nil {
		mux.HandleFunc("POST /ui/api/auth/oidc", h.handleOIDCStart)
		mux.HandleFunc("GET "+oidcCallbackPath, h.handleOIDCCallback)
	}
	mux.HandleFunc("GET /ui/api/devices", h.handleDevices)
	mux.HandleFunc("POST /ui/api/devices", h.handleDevicesSave)
	mux.HandleFunc("GET /ui/api/home", h.handleHome)
	mux.HandleFunc("GET /ui/api/about", h.handleAbout)
	mux.HandleFunc("POST /ui/api/daily-plan", h.handleDailyPlanSave)
	mux.HandleFunc("POST /ui/api/daily-plan/more", h.handleDailyPlanMore)
	mux.HandleFunc("POST /ui/api/progress/reset", h.handleProgressReset)
	mux.HandleFunc("GET /ui/api/params", h.handleParams)
	mux.HandleFunc("GET /ui/api/preferences", h.handlePreferences)
	mux.HandleFunc("POST /ui/api/preferences", h.handleLearnerPreferencesSave)
	mux.HandleFunc("GET /ui/api/exam-plan", h.handleExamPlan)
	for _, page := range h.pages {
		mux.HandleFunc("GET /ui/api/"+page.Name, h.signedIn(page.Get))
		if page.Post != nil {
			mux.HandleFunc("POST /ui/api/"+page.Name, h.signedIn(page.Post))
		}
	}
	mux.HandleFunc("GET /ui/api/reminder", h.handleReminderSettings)
	mux.HandleFunc("POST /ui/api/reminder", h.handleReminderSettingsSave)
	mux.HandleFunc("POST /ui/api/reminder/push", h.handleReminderPush)
	mux.HandleFunc("GET /ui/api/quiz", h.handleQuiz)
	mux.HandleFunc("POST /ui/api/answer", h.handleAnswer)
	mux.HandleFunc("GET /ui/api/stats", h.handleStats)
	mux.HandleFunc("GET /ui/api/browse", h.handleBrowse)
	mux.HandleFunc("GET /ui/api/browse/item", h.handleBrowseItem)
	mux.HandleFunc("POST /ui/api/browse/item/mark", h.handleBrowseItemMark)
	mux.HandleFunc("GET /ui/api/review", h.handleReview)
	mux.HandleFunc("POST /ui/api/review/rest/end", h.handleRestEnd)
	mux.HandleFunc("GET /ui/api/reading", h.handleReading)
	mux.HandleFunc("POST /ui/api/reading/shadow", h.handleShadow)
	mux.HandleFunc("POST /ui/api/reading/ask", h.handleReadingAsk)
	mux.HandleFunc("POST /ui/api/reading/own", h.handleOwnTextSave)
	mux.HandleFunc("POST /ui/api/reading/own/story", h.handleStory)
	mux.HandleFunc("POST /ui/api/reading/own/delete", h.handleOwnTextDelete)
	mux.HandleFunc("GET /ui/api/reading/words", h.handleReadingWords)
	mux.HandleFunc("POST /ui/api/reading/learn-next", h.handleReadingLearnNext)
	mux.HandleFunc("POST /ui/api/pronounce", h.handlePronounce)
	mux.HandleFunc("POST /ui/api/explain", h.handleExplain)
	mux.HandleFunc("POST /ui/api/mnemonic", h.handleWordMnemonic)
	mux.HandleFunc("POST /ui/api/summary", h.handleSummary)
	mux.HandleFunc("GET /ui/api/courses", h.handleCourses)
	mux.HandleFunc("POST /ui/api/courses/import", h.handleCourseImport)
	mux.HandleFunc("GET /ui/api/course", h.handleCourse)
	mux.HandleFunc("POST /ui/api/course/current", h.handleCourseCurrent)
	mux.HandleFunc("POST /ui/api/course/delete", h.handleCourseDelete)
	if h.accessTokens != nil {
		mux.HandleFunc("GET /ui/api/agents", h.handleAgents)
		mux.HandleFunc("POST /ui/api/agents", h.handleAgentsSave)
	}
	if h.corrections != nil {
		mux.HandleFunc("POST /ui/api/corrections", h.handleCorrectionSave)
		mux.HandleFunc("POST /ui/api/corrections/delete", h.handleCorrectionDelete)
	}
	if h.cardSuggestions != nil {
		mux.HandleFunc("POST /ui/api/suggestions/add", h.handleSuggestionAdd)
		mux.HandleFunc("POST /ui/api/suggestions/dismiss", h.handleSuggestionDismiss)
	}
	if h.ai.Enabled() {
		mux.HandleFunc("GET /ui/api/live", h.handleLivePage)
		mux.HandleFunc("POST /ui/api/live-token", h.handleLiveToken)
		mux.HandleFunc("GET /ui/api/role-play", h.handleRolePlayPage)
		mux.HandleFunc("POST /ui/api/role-play/turn", h.handleRolePlayTurn)
		if h.liveSessions != nil {
			mux.HandleFunc("POST /ui/api/live-transcript", h.handleLiveTranscript)
			mux.HandleFunc("GET /ui/api/admin/live-sessions", h.handleAdminLiveSessions)
			if h.liveReviews != nil {
				mux.HandleFunc("POST /ui/api/live-review", h.handleLiveReview)
				mux.HandleFunc("POST /ui/api/live-review/apply", h.handleLiveReviewApply)
			}
		}
	}
	if h.adminID != 0 {
		mux.HandleFunc("GET /ui/api/admin", h.handleAdmin)
		mux.HandleFunc("POST /ui/api/admin/remind", h.handleAdminTrigger)
		mux.HandleFunc("POST /ui/api/admin/access", h.handleAdminAccess)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		mux.HandleFunc(method+" /ui/api/", func(w http.ResponseWriter, r *http.Request) { renderError(w, r, http.StatusNotFound, "not found") })
	}
}

func (h *Handler) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	userID, hasSession := h.sessionUserID(r)
	accountID := ""
	if hasSession {
		accountID = strconv.FormatInt(userID, 10)
		h.touchSession(w, r)
	}
	var preferences *learnerPreferencesView
	if hasSession && h.preferences != nil {
		stored, found, err := h.preferences.LearnerPreferences(r.Context(), userID)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load learner preferences", "user_id", userID, "error", err)
		} else if found && json.Valid(stored.Settings) && json.Valid(stored.Prefs) {
			preferences = &learnerPreferencesView{Settings: stored.Settings, Prefs: stored.Prefs}
		}
	}
	data := struct {
		DevMode    bool
		AllowGuest bool
		// CodeSignIn offers the sign-in code form, BotSignIn says the Telegram
		// bot hands out codes, and LocalSignIn offers the one-tap local account.
		CodeSignIn bool
		BotSignIn  bool
		// ExternalSignIn names the provider on its button; empty hides it.
		ExternalSignIn string
		// JoinRequests lets a visitor ask for an account with that provider.
		JoinRequests bool
		LocalSignIn  bool
		HasSession   bool
		UserID       string
		AdminEnabled bool
		LiveEnabled  bool
		// SpeakEnabled shows pronunciation scoring, which spends Gemini credit.
		SpeakEnabled bool
		// ClipsEnabled is false for an account that hears browser speech instead
		// of the server's audio clips.
		ClipsEnabled bool
		Labels       map[string]any
		Kana         json.RawMessage
		Preferences  *learnerPreferencesView
		Language     studyLanguageView
		// Drills are the drills this server offers, in listing order.
		Drills []offeredDrillView
	}{DevMode: h.devMode, AllowGuest: h.access.Unrestricted(), CodeSignIn: h.otp != nil, BotSignIn: h.botSignIn, ExternalSignIn: h.externalSignInName(), JoinRequests: h.access.RequestsOpen(), LocalSignIn: h.localUserID > 0, HasSession: hasSession, UserID: accountID, AdminEnabled: h.adminID != 0, LiveEnabled: h.ai.Enabled(), SpeakEnabled: hasSession && h.aiAvailable(r.Context(), userID, domain.AIPronounce), ClipsEnabled: h.access.Unrestricted() || hasSession && h.access.Rights(r.Context(), userID).Audio, Labels: h.labels(), Kana: json.RawMessage(kanaJSONOnce), Preferences: preferences, Language: newStudyLanguageView(h.language), Drills: h.drillViews}
	if err := h.render(w, r, "bootstrap", data); err != nil {
		slog.ErrorContext(r.Context(), "failed to render the bootstrap data", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to load application")
	}
}

// studyLanguageView tells the web app what the deployment teaches: the
// target language for lang attributes, the voice for speech and the reading
// aid it shows.
type studyLanguageView struct {
	Target           string
	LearnerLanguages []string
	Reading          domain.ReadingAid
	SpeechVoice      string
}

func newStudyLanguageView(l domain.StudyLanguage) studyLanguageView {
	return studyLanguageView{Target: l.Target, LearnerLanguages: l.LearnerLanguages, Reading: l.Reading, SpeechVoice: l.SpeechVoice}
}
