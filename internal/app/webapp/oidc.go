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

// handleOIDCStart answers with the provider's page to open, to sign in or, for
// a signed-in learner, to link the provider to their account.
func (h *Handler) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var req struct {
		Link bool `json:"link"`
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		renderError(w, r, http.StatusBadRequest, "invalid request")
		return
	}
	if userID, ok := h.sessionUserID(r); req.Link && (!ok || userID < 0) {
		renderError(w, r, http.StatusForbidden, "unauthorized")
		return
	}
	attempt := oidc.NewAttempt()
	address, err := h.external.provider.AuthURL(r.Context(), attempt)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to start external sign-in", "error", err)
		renderError(w, r, http.StatusBadGateway, "sign-in provider unavailable")
		return
	}
	h.setAttemptCookie(w, attempt, req.Link)
	if err := json.NewEncoder(w).Encode(map[string]string{"url": address}); err != nil {
		slog.WarnContext(r.Context(), "failed to encode external sign-in", "error", err)
	}
}

// handleOIDCCallback is where the provider sends the browser back to.
func (h *Handler) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// The address holds the code; the app's pages must not pass it on.
	w.Header().Set("Referrer-Policy", "no-referrer")
	attempt, link, ok := h.takeAttemptCookie(w, r)
	outcome := oidcFailed
	query := r.URL.Query()
	switch {
	case !ok || subtle.ConstantTimeCompare([]byte(attempt.State), []byte(query.Get("state"))) != 1:
		slog.WarnContext(r.Context(), "external sign-in answered a browser that did not ask or asked too long ago")
	case query.Get("error") == "access_denied":
		outcome = oidcCancelled
	case query.Get("error") != "":
		slog.WarnContext(r.Context(), "external sign-in refused by the provider", "error", query.Get("error"))
	case !h.codeLimit.allow(clientKey(r, h.trustForwardedFor), time.Now()):
		slog.WarnContext(r.Context(), "external sign-in over the limit")
	default:
		who, err := h.external.provider.Exchange(r.Context(), query.Get("code"), attempt)
		if err != nil {
			slog.ErrorContext(r.Context(), "external sign-in failed", "error", err)
			break
		}
		if link {
			outcome = h.linkIdentity(r, who)
		} else {
			outcome = h.signInWithIdentity(w, r, who)
		}
	}
	target := "/ui/"
	switch {
	case link:
		target = "/ui/devices?link=" + outcome
	case outcome != "":
		target = "/ui/?sign_in=" + outcome
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// signInWithIdentity starts a session for the learner who linked who. It
// returns an empty outcome on success. An identity nobody linked is refused
// rather than given a new account, so a Google account alone opens nothing.
func (h *Handler) signInWithIdentity(w http.ResponseWriter, r *http.Request, who oidc.Identity) string {
	userID, ok, err := h.identities.IdentityUser(r.Context(), who.Issuer, who.Subject)
	switch {
	case err != nil:
		slog.ErrorContext(r.Context(), "failed to look up external identity", "error", err)
		return oidcFailed
	case !ok:
		return oidcUnlinked
	case !h.allowlist.IsAuthorized(userID):
		return oidcNotAllowed
	}
	if err := h.issueSessionCookie(w, r, userID, deviceName(r.UserAgent()), deviceSession); err != nil {
		slog.ErrorContext(r.Context(), "failed to issue session cookie", "error", err)
		return oidcFailed
	}
	return ""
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

// setAttemptCookie keeps the attempt in the browser that started it, so no
// other browser can finish it. Lax lets it come along when the provider sends
// the browser back.
func (h *Handler) setAttemptCookie(w http.ResponseWriter, a oidc.Attempt, link bool) {
	mode := "in"
	if link {
		mode = "link"
	}
	http.SetCookie(w, h.attemptCookie(strings.Join([]string{a.State, a.Nonce, a.Verifier, mode}, "."), oidcAttemptMaxAge))
}

func (h *Handler) takeAttemptCookie(w http.ResponseWriter, r *http.Request) (a oidc.Attempt, link, ok bool) {
	spent := h.attemptCookie("", -time.Second)
	cookie, err := r.Cookie(spent.Name)
	if err != nil {
		return oidc.Attempt{}, false, false
	}
	http.SetCookie(w, spent)
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 4 || parts[0] == "" {
		return oidc.Attempt{}, false, false
	}
	return oidc.Attempt{State: parts[0], Nonce: parts[1], Verifier: parts[2]}, parts[3] == "link", true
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
