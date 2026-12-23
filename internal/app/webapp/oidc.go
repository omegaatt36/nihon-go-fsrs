package webapp

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/oidc"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
)

const (
	oidcCallbackPath = "/ui/auth/callback"
	oidcCookieName   = "nihongo_oidc"
	// oidcAttemptMaxAge is how long the learner may stay on the provider's page.
	oidcAttemptMaxAge = 10 * time.Minute

	googleIssuer = "https://accounts.google.com"
)

// What the callback tells the page it returns to. The sign-in page and the
// devices page each show their own words for it.
const (
	oidcLinked     = "linked"
	oidcCancelled  = "cancelled"
	oidcUnlinked   = "unlinked"
	oidcTaken      = "taken"
	oidcNotAllowed = "not_allowed"
	oidcFailed     = "failed"
	// These answer someone who asked to join.
	oidcRequested = "requested"
	oidcPending   = "pending"
	oidcDeclined  = "declined"
	oidcBusy      = "busy"
)

// What the browser went to the provider for.
const (
	attemptSignIn = "in"
	attemptLink   = "link"
	attemptJoin   = "join"
)

// Asking to join is rare for one household, so each client may ask a few
// times an hour.
const (
	joinsPerWindow = 5
	joinWindow     = time.Hour
)

// IdentityRepository keeps which outside sign-ins belong to which learner.
type IdentityRepository interface {
	LinkIdentity(ctx context.Context, id domain.Identity) (linked bool, err error)
	IdentityUser(ctx context.Context, issuer, subject string) (userID int64, ok bool, err error)
	UserIdentities(ctx context.Context, userID int64) ([]domain.Identity, error)
	UnlinkIdentity(ctx context.Context, userID, id int64) (removed bool, err error)
}

// OIDCConfig is a deployment's client at an OpenID Connect provider.
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// Name is the provider's name on the button; empty uses Google, or the
	// issuer's host.
	Name string
	// PublicURL is the address learners reach the server at.
	PublicURL string
}

// ExternalSignIn signs learners in with an OpenID Connect provider they linked
// to their account beforehand.
type ExternalSignIn struct {
	provider *oidc.Provider
	name     string
}

// NewExternalSignIn returns nil when cfg names no client, which leaves the
// feature off.
func NewExternalSignIn(cfg OIDCConfig) (*ExternalSignIn, error) {
	if cfg.ClientID == "" && cfg.ClientSecret == "" {
		return nil, nil
	}
	origin, err := publicOrigin(cfg.PublicURL)
	if err != nil {
		return nil, fmt.Errorf("OIDC sign-in needs PUBLIC_URL: %w", err)
	}
	provider, err := oidc.New(oidc.Config{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
		RedirectURL: origin + oidcCallbackPath,
	})
	if err != nil {
		return nil, err
	}
	name := cfg.Name
	if name == "" && cfg.Issuer == googleIssuer {
		name = "Google"
	}
	if name == "" {
		issuer, err := url.Parse(cfg.Issuer)
		if err != nil {
			return nil, err
		}
		name = issuer.Hostname()
	}
	return &ExternalSignIn{provider: provider, name: name}, nil
}

// externalSignInName is empty while the feature is off.
func (h *Handler) externalSignInName() string {
	if h.external == nil {
		return ""
	}
	return h.external.name
}

// handleOIDCStart answers with the provider's page to open: to sign in, to ask
// to join or, for a signed-in learner, to link the provider to their account.
func (h *Handler) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var req struct {
		Link bool `json:"link"`
		Join bool `json:"join"`
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		renderError(w, r, http.StatusBadRequest, "invalid request")
		return
	}
	if userID, ok := h.sessionUserID(r); req.Link && (!ok || userID < 0) {
		renderError(w, r, http.StatusForbidden, "unauthorized")
		return
	}
	started := oidcAttempt{Attempt: oidc.NewAttempt(), mode: attemptSignIn}
	switch {
	case req.Link:
		started.mode = attemptLink
	case req.Join:
		if !h.access.RequestsOpen() {
			renderError(w, r, http.StatusForbidden, "unauthorized")
			return
		}
		started.mode = attemptJoin
	}
	if zone := strings.TrimSpace(r.Header.Get(timezoneHeader)); zone != "" {
		if _, err := domain.ParseTimezone(zone); err == nil {
			started.zone = zone
		}
	}
	address, err := h.external.provider.AuthURL(r.Context(), started.Attempt)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to start external sign-in", "error", err)
		renderError(w, r, http.StatusBadGateway, "sign-in provider unavailable")
		return
	}
	h.setAttemptCookie(w, started)
	if err := json.NewEncoder(w).Encode(map[string]string{"url": address}); err != nil {
		slog.WarnContext(r.Context(), "failed to encode external sign-in", "error", err)
	}
}

// handleOIDCCallback is where the provider sends the browser back to.
func (h *Handler) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// The address holds the code; the app's pages must not pass it on.
	w.Header().Set("Referrer-Policy", "no-referrer")
	attempt, ok := h.takeAttemptCookie(w, r)
	outcome := oidcFailed
	query := r.URL.Query()
	switch {
	case !ok || subtle.ConstantTimeCompare([]byte(attempt.State), []byte(query.Get("state"))) != 1:
		h.proxies.logSecurity(r, eventSignInFailed, reasonProvider)
	case query.Get("error") == "access_denied":
		outcome = oidcCancelled
	case query.Get("error") != "":
		slog.WarnContext(r.Context(), "external sign-in refused by the provider", "error", query.Get("error"))
	case !h.admit(r, h.codeLimit, reasonProvider):
	default:
		who, err := h.external.provider.Exchange(r.Context(), query.Get("code"), attempt.Attempt)
		if err != nil {
			slog.ErrorContext(r.Context(), "external sign-in failed", "error", err)
			h.proxies.logSecurity(r, eventSignInFailed, reasonProvider)
			break
		}
		if attempt.mode == attemptLink {
			outcome = h.linkIdentity(r, who)
		} else {
			outcome = h.signInWithIdentity(w, r, who, attempt)
		}
	}
	target := "/ui/"
	switch {
	case attempt.mode == attemptLink:
		target = "/ui/devices?link=" + outcome
	case outcome != "":
		target = "/ui/?sign_in=" + outcome
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// signInWithIdentity starts a session for the learner who linked who. It
// returns an empty outcome on success. An identity nobody linked gets no
// session and no account, so a Google account alone opens nothing: at most it
// leaves a request for the admin to answer.
func (h *Handler) signInWithIdentity(w http.ResponseWriter, r *http.Request, who oidc.Identity, attempt oidcAttempt) string {
	userID, ok, err := h.identities.IdentityUser(r.Context(), who.Issuer, who.Subject)
	switch {
	case err != nil:
		slog.ErrorContext(r.Context(), "failed to look up external identity", "error", err)
		return oidcFailed
	case !ok:
		return h.joinRequest(r, who, attempt.mode == attemptJoin)
	case !h.access.Allowed(r.Context(), userID):
		h.proxies.logSecurity(r, eventSignInFailed, reasonNotAllowed)
		return oidcNotAllowed
	}
	if err := h.issueSessionCookie(w, r, userID, deviceName(r.UserAgent()), deviceSession); err != nil {
		slog.ErrorContext(r.Context(), "failed to issue session cookie", "error", err)
		return oidcFailed
	}
	h.adoptTimezone(r, userID, attempt.zone)
	return ""
}

// joinRequest tells someone without an account where their request stands, and
// sends one when they ask to.
func (h *Handler) joinRequest(r *http.Request, who oidc.Identity, ask bool) string {
	state, err := h.access.RequestState(r.Context(), who.Issuer, who.Subject)
	if err == nil && state == access.RequestNone && ask {
		if !h.admit(r, h.joinLimit, reasonJoin) {
			return oidcBusy
		}
		state, err = h.access.Request(r.Context(), domain.JoinRequest{Issuer: who.Issuer, Subject: who.Subject, Email: who.Email, EmailVerified: who.EmailVerified})
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "join request failed", "error", err)
		return oidcFailed
	}
	switch state {
	case access.RequestSent:
		h.proxies.logSecurity(r, eventJoin, reasonRequested)
		return oidcRequested
	case access.RequestPending:
		return oidcPending
	case access.RequestDeclined:
		h.proxies.logSecurity(r, eventJoin, reasonRepeated)
		return oidcDeclined
	case access.RequestQueueFull:
		h.proxies.logSecurity(r, eventJoin, reasonQueueFull)
		return oidcBusy
	default:
		return oidcUnlinked
	}
}

func (h *Handler) linkIdentity(r *http.Request, who oidc.Identity) string {
	userID, ok := h.sessionUserID(r)
	if !ok || userID < 0 {
		return oidcFailed
	}
	linked, err := h.identities.LinkIdentity(r.Context(), domain.Identity{
		UserID: userID, Issuer: who.Issuer, Subject: who.Subject,
		Label: cmp.Or(who.Email, h.external.name), LinkedAt: time.Now(),
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to link external identity", "user_id", userID, "error", err)
		return oidcFailed
	}
	if !linked {
		return oidcTaken
	}
	slog.InfoContext(r.Context(), "external identity linked", "user_id", userID)
	return oidcLinked
}

// linkOutcome is what the devices page says after the learner comes back from
// the provider; failed picks between a notice and an error.
func (h *Handler) linkOutcome(r *http.Request) (text string, failed bool) {
	name := h.externalSignInName()
	switch r.URL.Query().Get("link") {
	case oidcLinked:
		return localeText(r, name+" is linked. You can sign in with it on your other devices.", "已連結 "+name+"，其他裝置也能用它登入了。"), false
	case oidcTaken:
		return localeText(r, "That "+name+" account is already linked to another learner here.", "這個 "+name+" 帳號已經連結到這裡的另一位學習者。"), true
	case oidcCancelled:
		return localeText(r, name+" was not linked.", "沒有連結 "+name+"。"), true
	case oidcFailed:
		return localeText(r, "Could not link "+name+". Please try again.", "無法連結 "+name+"，請再試一次。"), true
	default:
		return "", false
	}
}

// oidcAttempt is a trip to the provider: what for, and the time zone the
// browser reported, which its way back does not carry.
type oidcAttempt struct {
	oidc.Attempt
	mode string
	zone string
}

// setAttemptCookie keeps the attempt in the browser that started it, so no
// other browser can finish it. Lax lets it come along when the provider sends
// the browser back.
func (h *Handler) setAttemptCookie(w http.ResponseWriter, a oidcAttempt) {
	http.SetCookie(w, h.attemptCookie(strings.Join([]string{a.State, a.Nonce, a.Verifier, a.mode, a.zone}, "."), oidcAttemptMaxAge))
}

func (h *Handler) takeAttemptCookie(w http.ResponseWriter, r *http.Request) (a oidcAttempt, ok bool) {
	spent := h.attemptCookie("", -time.Second)
	cookie, err := r.Cookie(spent.Name)
	if err != nil {
		return oidcAttempt{}, false
	}
	http.SetCookie(w, spent)
	parts := strings.SplitN(cookie.Value, ".", 5)
	if len(parts) != 5 || parts[0] == "" {
		return oidcAttempt{}, false
	}
	return oidcAttempt{Attempt: oidc.Attempt{State: parts[0], Nonce: parts[1], Verifier: parts[2]}, mode: parts[3], zone: parts[4]}, true
}

func (h *Handler) attemptCookie(value string, ttl time.Duration) *http.Cookie {
	name := oidcCookieName
	if !h.devMode {
		// The prefix keeps a neighbouring subdomain from planting one.
		name = "__Host-" + name
	}
	return &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(ttl.Seconds()),
		HttpOnly: true, Secure: !h.devMode, SameSite: http.SameSiteLaxMode,
	}
}
