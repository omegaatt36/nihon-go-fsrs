package webapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

type apiView struct {
	View string `json:"view"`
	Data any    `json:"data"`
}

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
	for _, request := range h.pageRequests() {
		mux.HandleFunc(request.Method+" /ui/api/"+request.Path, h.signedIn(request.Serve))
	}
	mux.HandleFunc("GET /ui/api/reminder", h.handleReminderSettings)
	mux.HandleFunc("POST /ui/api/reminder", h.handleReminderSettingsSave)
	mux.HandleFunc("POST /ui/api/reminder/push", h.handleReminderPush)
	mux.HandleFunc("GET /ui/api/quiz", h.handleQuiz)
	mux.HandleFunc("POST /ui/api/answer", h.handleAnswer)
	mux.HandleFunc("GET /ui/api/stats", h.handleStats)
	mux.HandleFunc("GET /ui/api/review", h.handleReview)
	mux.HandleFunc("POST /ui/api/review/rest/end", h.handleRestEnd)
	if h.pronounce != nil {
		mux.HandleFunc("POST /ui/api/pronounce", h.signedIn(h.pronounce))
	}
	mux.HandleFunc("POST /ui/api/explain", h.handleExplain)
	mux.HandleFunc("POST /ui/api/summary", h.handleSummary)
	mux.HandleFunc("GET /ui/api/courses", h.handleCourses)
	mux.HandleFunc("POST /ui/api/courses/import", h.handleCourseImport)
	mux.HandleFunc("GET /ui/api/course", h.handleCourse)
	mux.HandleFunc("POST /ui/api/course/current", h.handleCourseCurrent)
	mux.HandleFunc("POST /ui/api/course/delete", h.handleCourseDelete)
	if h.mnemonics != nil {
		mux.HandleFunc("GET /ui/api/word", h.signedIn(h.handleCourseWord))
		mux.HandleFunc("POST /ui/api/mnemonic", h.signedIn(h.courseMnemonics().Write))
	}
	if h.courseShadow {
		mux.HandleFunc("GET /ui/api/shadow", h.signedIn(h.handleShadow))
		mux.HandleFunc("POST /ui/api/shadow", h.signedIn(h.handleShadowRating))
	}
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
		AppName        string
		DevMode        bool
		AllowGuest     bool
		CodeSignIn     bool
		BotSignIn      bool
		ExternalSignIn string
		JoinRequests   bool
		LocalSignIn    bool
		HasSession     bool
		UserID         string
		AdminEnabled   bool
		LiveEnabled    bool
		SpeakEnabled   bool
		ClipsEnabled   bool
		Labels         map[string]any
		Kana           []map[string]string
		Preferences    *learnerPreferencesView
		Language       studyLanguageView
		Drills         []offeredDrillView
		Scenes         map[string]map[string]roleplay.SceneText
	}{AppName: h.appName, DevMode: h.devMode, AllowGuest: h.access.Unrestricted(), CodeSignIn: h.usesCodes(), BotSignIn: h.botSignIn, ExternalSignIn: h.externalSignInName(), JoinRequests: h.access.RequestsOpen(), LocalSignIn: h.localUserID > 0, HasSession: hasSession, UserID: accountID, AdminEnabled: h.adminID != 0, LiveEnabled: h.ai.Enabled(), SpeakEnabled: hasSession && h.pronounce != nil && h.aiAvailable(r.Context(), userID, ai.Pronounce), ClipsEnabled: h.access.Unrestricted() || hasSession && h.access.Rights(r.Context(), userID).Audio, Labels: h.labels(), Kana: append([]map[string]string{}, h.kana...), Preferences: preferences, Language: newStudyLanguageView(h.language), Drills: h.drillViews, Scenes: h.sceneTexts()}
	if err := h.render(w, r, "bootstrap", data); err != nil {
		slog.ErrorContext(r.Context(), "failed to render the bootstrap data", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to load application")
	}
}

type studyLanguageView struct {
	Target           string
	LearnerLanguages []string
	Reading          language.ReadingAid
	SpeechVoice      string
	Greeting         string
	CourseSample     language.CourseSample
}

func newStudyLanguageView(l language.Language) studyLanguageView {
	return studyLanguageView{Target: l.Target, LearnerLanguages: l.LearnerLanguages, Reading: l.Reading, SpeechVoice: l.SpeechVoice, Greeting: l.Greeting, CourseSample: l.CourseSample}
}
