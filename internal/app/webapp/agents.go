package webapp

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

// tokenLifetimes are the choices the page offers, in days; 0 never expires.
var tokenLifetimes = map[string]time.Duration{
	"30":  30 * 24 * time.Hour,
	"90":  90 * 24 * time.Hour,
	"365": 365 * 24 * time.Hour,
	"0":   0,
}

// agentsView is the page where a learner lets AI assistants read their
// progress.
type agentsView struct {
	Tokens []agentTokenView
	// NewToken is the secret of a token just issued. It is shown once and
	// never again.
	NewToken string
	Error    string
	// Guest is set for a guest account, which cannot hold tokens.
	Guest bool
	// ServerURL is the MCP endpoint to add as a connector; empty while OAuth
	// is off, as the server does not know its public address then.
	ServerURL string
	// Apps are the AI apps the learner allowed through OAuth, one row per
	// app however many times it signed in.
	Apps []agentAppView
	// Suggest says assistants may be allowed to suggest cards.
	Suggest bool
	status  int
}

type agentAppView struct {
	ClientID    string
	Name        string
	Host        string
	ConnectedAt time.Time
	LastUsedAt  time.Time
	// CanSuggest says the learner let the app suggest cards.
	CanSuggest bool
}

type agentTokenView struct {
	ID         string
	Name       string
	CreatedAt  time.Time
	ExpiresAt  *time.Time `json:",omitempty"`
	LastUsedAt *time.Time `json:",omitempty"`
	// CanSuggest says the token may suggest cards.
	CanSuggest bool
}

func (h *Handler) handleAgents(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	h.renderAgents(w, r, userID, agentsView{})
}

// handleAgentsSave issues a personal token (action=create) or revokes one
// (action=revoke), then shows the page again.
func (h *Handler) handleAgentsSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	view := agentsView{}
	switch r.Form.Get("action") {
	case "create":
		ttl, known := tokenLifetimes[r.Form.Get("days")]
		if !known {
			renderError(w, r, http.StatusBadRequest, "invalid token lifetime")
			return
		}
		scope := domain.ScopeProgressRead
		if r.Form.Get("suggest") == "1" && h.cardSuggestions != nil {
			scope += " " + domain.ScopeCardsSuggest
		}
		issued, err := h.accessTokens.Issue(r.Context(), accesstoken.IssueRequest{
			UserID: userID, Name: r.Form.Get("name"), Scope: scope, TTL: ttl,
		}, time.Now())
		switch {
		case err == nil:
			view.NewToken = issued.Secret
			slog.InfoContext(r.Context(), "access token issued", "user_id", userID, "token_id", issued.Token.ID)
		case errors.Is(err, accesstoken.ErrBadName):
			view.Error, view.status = localeText(r, "Give the token a name of up to 64 characters.", "請替權杖取一個 64 字以內的名稱。"), http.StatusUnprocessableEntity
		case errors.Is(err, accesstoken.ErrTooMany):
			view.Error, view.status = localeText(r, "You already have "+strconv.Itoa(accesstoken.MaxPersonal)+" tokens. Revoke one first.", "你已經有 "+strconv.Itoa(accesstoken.MaxPersonal)+" 個權杖，請先撤銷一個。"), http.StatusUnprocessableEntity
		case errors.Is(err, accesstoken.ErrGuest):
			view.status = http.StatusForbidden
		default:
			slog.ErrorContext(r.Context(), "failed to issue access token", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not create the token. Please try again.", "無法建立權杖，請再試一次。"), http.StatusInternalServerError
		}
	case "revoke":
		err := h.accessTokens.Revoke(r.Context(), userID, r.Form.Get("id"))
		switch {
		case err == nil:
			slog.InfoContext(r.Context(), "access token revoked", "user_id", userID, "token_id", r.Form.Get("id"))
		case errors.Is(err, accesstoken.ErrNotFound):
			view.Error, view.status = localeText(r, "That token no longer exists.", "這個權杖已經不存在。"), http.StatusNotFound
		default:
			slog.ErrorContext(r.Context(), "failed to revoke access token", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not revoke the token. Please try again.", "無法撤銷權杖，請再試一次。"), http.StatusInternalServerError
		}
	case "disconnect":
		if h.oauth == nil {
			renderError(w, r, http.StatusBadRequest, "unknown action")
			return
		}
		clientID := r.Form.Get("client_id")
		deleted, err := h.oauth.service.Disconnect(r.Context(), userID, clientID)
		switch {
		case err != nil:
			slog.ErrorContext(r.Context(), "failed to disconnect oauth client", "user_id", userID, "client_id", clientID, "error", err)
			view.Error, view.status = localeText(r, "Could not disconnect the app. Please try again.", "無法中斷這個 App 的連線，請再試一次。"), http.StatusInternalServerError
		case !deleted:
			view.Error, view.status = localeText(r, "That app is no longer connected.", "這個 App 已經沒有連線。"), http.StatusNotFound
		default:
			slog.InfoContext(r.Context(), "oauth client disconnected", "user_id", userID, "client_id", clientID)
		}
	default:
		renderError(w, r, http.StatusBadRequest, "unknown action")
		return
	}
	h.renderAgents(w, r, userID, view)
}

func (h *Handler) renderAgents(w http.ResponseWriter, r *http.Request, userID int64, view agentsView) {
	view.Guest = userID < 0
	view.Suggest = h.cardSuggestions != nil
	if !view.Guest {
		tokens, err := h.accessTokens.Personal(r.Context(), userID, time.Now())
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to list access tokens", "user_id", userID, "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		for _, t := range tokens {
			view.Tokens = append(view.Tokens, agentTokenView{
				ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, ExpiresAt: optionalTime(t.ExpiresAt), LastUsedAt: optionalTime(t.LastUsedAt),
				CanSuggest: view.Suggest && accesstoken.HasScope(t.Scope, domain.ScopeCardsSuggest),
			})
		}
	}
	if h.oauth != nil {
		view.ServerURL = h.oauth.service.Resource()
		if !view.Guest {
			grants, err := h.oauth.service.Grants(r.Context(), userID, time.Now())
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to list oauth grants", "user_id", userID, "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			view.Apps = connectedApps(grants, view.Suggest)
		}
	}
	if err := h.render(w, r, "agents", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render agents page", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// connectedApps folds grants into one row per app, newest first. An app that
// signed in twice keeps its first connection date and its latest use, and
// may suggest cards when any of its grants allows that and suggest is on.
func connectedApps(grants []domain.OAuthGrant, suggest bool) []agentAppView {
	var apps []agentAppView
	index := map[string]int{}
	for _, g := range grants {
		canSuggest := suggest && accesstoken.HasScope(g.Scope, domain.ScopeCardsSuggest)
		i, seen := index[g.ClientID]
		if !seen {
			host := g.ClientID
			if u, err := url.Parse(g.ClientID); err == nil {
				host = u.Host
			}
			index[g.ClientID] = len(apps)
			apps = append(apps, agentAppView{ClientID: g.ClientID, Name: g.ClientName, Host: host, ConnectedAt: g.CreatedAt, LastUsedAt: g.LastUsedAt, CanSuggest: canSuggest})
			continue
		}
		apps[i].CanSuggest = apps[i].CanSuggest || canSuggest
		if g.CreatedAt.Before(apps[i].ConnectedAt) {
			apps[i].ConnectedAt = g.CreatedAt
		}
		if g.LastUsedAt.After(apps[i].LastUsedAt) {
			apps[i].LastUsedAt = g.LastUsedAt
		}
	}
	return apps
}

func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
