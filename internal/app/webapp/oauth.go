package webapp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ratelimit"
)

const (
	oauthAuthorizePath     = "/oauth/authorize"
	oauthTokenPath         = "/oauth/token"
	oauthRevokePath        = "/oauth/revoke"
	protectedResourcePath  = "/.well-known/oauth-protected-resource"
	authServerMetadataPath = "/.well-known/oauth-authorization-server"

	// oauthRequestsPerWindow caps sign-in traffic per client address; each
	// consent page may fetch a client metadata document.
	oauthRequestsPerWindow = 60
	oauthRequestWindow     = time.Minute
	oauthLimiterKeys       = 10000
	oauthFormLimit         = 16 << 10
)

// MCPResource checks a deployment's public URL and returns the URL of its MCP
// endpoint, the resource OAuth tokens are issued for.
func MCPResource(publicURL string) (string, error) {
	origin, err := publicOrigin(publicURL)
	if err != nil {
		return "", err
	}
	return origin + mcpPath, nil
}

// publicOrigin returns a deployment's public URL without a trailing slash. It
// must be HTTPS, or plain HTTP on a loopback host for local testing, and have
// no path.
func publicOrigin(publicURL string) (string, error) {
	u, err := url.Parse(publicURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("public URL %q must be an absolute URL with no query", publicURL)
	}
	if !secureOrLoopback(u) {
		return "", fmt.Errorf("public URL %q must use https", publicURL)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("public URL %q must not have a path", publicURL)
	}
	return u.Scheme + "://" + u.Host, nil
}

func newFormKey() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}

// oauthServer lets AI apps sign in to the MCP endpoint on a learner's behalf.
type oauthServer struct {
	service *oauth.Service
	// suggest says the server keeps card suggestions, so an app may ask for
	// cards:suggest; otherwise that scope is neither offered nor granted.
	suggest bool
	// issuer is the deployment's public URL without a trailing slash.
	issuer  string
	clients *clientResolver
	// formKey signs consent forms to the session that saw them; it is new at
	// every start, so a restart voids consent pages left open.
	formKey []byte
	limit   *ratelimit.Limiter
	// replay remembers the jti of each private_key_jwt assertion.
	replay  *assertionReplay
	proxies Proxies
}

func newOAuthServer(service *oauth.Service, publicURL string, clientHosts []string, proxies Proxies) (*oauthServer, error) {
	resource, err := MCPResource(publicURL)
	if err != nil {
		return nil, err
	}
	if resource != service.Resource() {
		return nil, fmt.Errorf("oauth resource %q does not match public URL %q", service.Resource(), publicURL)
	}
	var hosts []string
	for _, h := range clientHosts {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		hosts = DefaultOAuthClientHosts
	}
	return &oauthServer{
		service: service,
		issuer:  strings.TrimSuffix(resource, mcpPath),
		clients: newClientResolver(hosts, fetchClientMetadata),
		formKey: newFormKey(),
		limit:   ratelimit.New(oauthRequestsPerWindow, oauthRequestWindow, oauthLimiterKeys),
		replay:  newAssertionReplay(),
		proxies: proxies,
	}, nil
}

// admit counts a request against the caller's limit.
func (o *oauthServer) admit(r *http.Request) bool {
	if o.limit.Allow(o.proxies.limiterKey(r), time.Now()) {
		return true
	}
	o.proxies.logSecurity(r, eventRateLimited, reasonOAuth)
	return false
}

// resourceMetadataURL is where the MCP endpoint's 401 points clients.
func (o *oauthServer) resourceMetadataURL() string {
	return o.issuer + protectedResourcePath + mcpPath
}

func (h *Handler) registerOAuthRoutes(mux router) {
	if h.oauth == nil {
		return
	}
	mux.HandleFunc("GET "+protectedResourcePath, h.oauth.handleProtectedResource)
	mux.HandleFunc("GET "+protectedResourcePath+mcpPath, h.oauth.handleProtectedResource)
	mux.HandleFunc("GET "+authServerMetadataPath, h.oauth.handleServerMetadata)
	mux.HandleFunc("GET "+oauthAuthorizePath, h.handleOAuthAuthorize)
	mux.HandleFunc("POST "+oauthAuthorizePath, h.handleOAuthDecision)
	mux.HandleFunc("POST "+oauthTokenPath, h.oauth.handleToken)
	mux.HandleFunc("POST "+oauthRevokePath, h.oauth.handleRevoke)
}

// handleProtectedResource serves RFC 9728 metadata for the MCP endpoint.
func (o *oauthServer) handleProtectedResource(w http.ResponseWriter, _ *http.Request) {
	writeMetadata(w, map[string]any{
		"resource":                 o.service.Resource(),
		"resource_name":            "nihon-go-fsrs",
		"authorization_servers":    []string{o.issuer},
		"scopes_supported":         o.scopes(),
		"bearer_methods_supported": []string{"header"},
	})
}

// scopes are the scopes the server offers.
func (o *oauthServer) scopes() []string {
	if o.suggest {
		return oauth.Scopes
	}
	return []string{domain.ScopeProgressRead}
}

// handleServerMetadata serves RFC 8414 authorization server metadata.
func (o *oauthServer) handleServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeMetadata(w, map[string]any{
		"issuer":                                                o.issuer,
		"authorization_endpoint":                                o.issuer + oauthAuthorizePath,
		"token_endpoint":                                        o.issuer + oauthTokenPath,
		"revocation_endpoint":                                   o.issuer + oauthRevokePath,
		"response_types_supported":                              []string{"code"},
		"grant_types_supported":                                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":                      []string{"S256"},
		"token_endpoint_auth_methods_supported":                 supportedAuthMethods,
		"token_endpoint_auth_signing_alg_values_supported":      supportedAssertionAlgs,
		"revocation_endpoint_auth_methods_supported":            supportedAuthMethods,
		"revocation_endpoint_auth_signing_alg_values_supported": supportedAssertionAlgs,
		"scopes_supported":                                      o.scopes(),
		"client_id_metadata_document_supported":                 true,
		"authorization_response_iss_parameter_supported":        true,
	})
}

// writeMetadata answers a discovery request. Browser-based clients read
// these documents too, so any origin may.
func writeMetadata(w http.ResponseWriter, doc map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "max-age=3600")
	_ = json.NewEncoder(w).Encode(doc)
}

// authorizeRequest is a validated authorization request.
type authorizeRequest struct {
	client      oauthClient
	redirectURI string
	state       string
	challenge   string
	scope       string
	resource    string
}

// authorizeError is a bad authorization request. Until the client and its
// redirect URI check out, the learner is told on the page; after that the
// error goes back to the client, as RFC 6749 section 4.1.2.1 asks.
type authorizeError struct {
	redirect    bool
	code        string
	description string
}

func (o *oauthServer) parseAuthorize(ctx context.Context, q url.Values, now time.Time) (authorizeRequest, *authorizeError) {
	client, err := o.clients.resolve(ctx, q.Get("client_id"), now)
	if err != nil {
		slog.InfoContext(ctx, "oauth client refused", "client_id", q.Get("client_id"), "error", err)
		if errors.Is(err, errClientNotAllowed) {
			return authorizeRequest{}, &authorizeError{code: "unauthorized_client", description: "This app is not allowed to connect to this server."}
		}
		return authorizeRequest{}, &authorizeError{code: "invalid_client", description: "This app's sign-in details could not be read."}
	}
	req := authorizeRequest{client: client, redirectURI: q.Get("redirect_uri"), state: q.Get("state"), challenge: q.Get("code_challenge"), resource: q.Get("resource")}
	if req.redirectURI == "" && len(client.RedirectURIs) == 1 {
		req.redirectURI = client.RedirectURIs[0]
	}
	if !client.allowsRedirect(req.redirectURI) {
		return authorizeRequest{}, &authorizeError{code: "invalid_request", description: "The app asked to return to an address it did not register."}
	}
	switch {
	case q.Get("response_type") != "code":
		return req, &authorizeError{redirect: true, code: "unsupported_response_type", description: "only the code flow is supported"}
	case req.challenge == "" || q.Get("code_challenge_method") != "S256":
		return req, &authorizeError{redirect: true, code: "invalid_request", description: "PKCE with S256 is required"}
	}
	if req.scope, err = oauth.CheckScope(q.Get("scope")); err != nil {
		return req, &authorizeError{redirect: true, code: "invalid_scope", description: "only " + strings.Join(o.scopes(), " and ") + " are offered"}
	}
	req.scope = oauth.NarrowScope(req.scope, o.suggest)
	if err := o.service.CheckResource(req.resource); err != nil {
		return req, &authorizeError{redirect: true, code: "invalid_target", description: "unknown resource"}
	}
	return req, nil
}

// redirect sends the browser back to the client with params, plus the
// issuer so the client can tell which server answered (RFC 9207).
func (o *oauthServer) redirect(w http.ResponseWriter, r *http.Request, req authorizeRequest, params url.Values) {
	u, err := url.Parse(req.redirectURI)
	if err != nil {
		renderOAuthMessage(w, r, http.StatusBadRequest, oauthText(r, "The app's return address is invalid.", "這個 App 的返回網址無效。"))
		return
	}
	q := u.Query()
	maps.Copy(q, params)
	if req.state != "" {
		q.Set("state", req.state)
	}
	q.Set("iss", o.issuer)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

func (o *oauthServer) refuse(w http.ResponseWriter, r *http.Request, req authorizeRequest, aerr *authorizeError) {
	if aerr.redirect {
		o.redirect(w, r, req, url.Values{"error": {aerr.code}, "error_description": {aerr.description}})
		return
	}
	msg := oauthText(r, aerr.description, "這個 App 無法連線：資料有誤或未獲允許。")
	if aerr.code == "unauthorized_client" {
		msg = oauthText(r, aerr.description, "這個伺服器不允許這個 App 連線。")
	}
	renderOAuthMessage(w, r, http.StatusBadRequest, msg)
}

// handleOAuthAuthorize shows the consent page, or asks the learner to sign
// in first.
func (h *Handler) handleOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	o := h.oauth
	if !o.admit(r) {
		renderOAuthMessage(w, r, http.StatusTooManyRequests, oauthText(r, "Too many attempts. Please wait a minute.", "嘗試太多次，請稍候一分鐘。"))
		return
	}
	req, aerr := o.parseAuthorize(r.Context(), r.URL.Query(), time.Now())
	if aerr != nil {
		o.refuse(w, r, req, aerr)
		return
	}
	userID, ok := h.sessionUserID(r)
	if !ok {
		renderOAuthSignIn(w, r, "/ui/?resume="+url.QueryEscape(r.URL.RequestURI()))
		return
	}
	if userID < 0 {
		renderOAuthMessage(w, r, http.StatusForbidden, oauthText(r, "Guest accounts cannot connect apps. Sign in to an account first.", "訪客帳號無法連接 App，請先登入帳號。"))
		return
	}
	renderOAuthConsent(w, r, req, o.formToken(h.readSessionCookie(r), req))
}

// handleOAuthDecision records the learner's answer on the consent page.
func (h *Handler) handleOAuthDecision(w http.ResponseWriter, r *http.Request) {
	o := h.oauth
	r.Body = http.MaxBytesReader(w, r.Body, oauthFormLimit)
	if err := r.ParseForm(); err != nil {
		renderOAuthMessage(w, r, http.StatusBadRequest, oauthText(r, "The form could not be read.", "無法讀取表單。"))
		return
	}
	req, aerr := o.parseAuthorize(r.Context(), r.PostForm, time.Now())
	if aerr != nil {
		o.refuse(w, r, req, aerr)
		return
	}
	userID, ok := h.sessionUserID(r)
	if !ok || userID < 0 || !hmac.Equal([]byte(r.PostForm.Get("form_token")), []byte(o.formToken(h.readSessionCookie(r), req))) {
		renderOAuthMessage(w, r, http.StatusForbidden, oauthText(r, "This page has expired. Start connecting from the app again.", "這個頁面已失效，請回到 App 重新連線。"))
		return
	}
	if r.PostForm.Get("decision") != "allow" {
		o.redirect(w, r, req, url.Values{"error": {"access_denied"}})
		return
	}
	code, err := o.service.Authorize(oauth.AuthorizeRequest{
		UserID: userID, ClientID: req.client.ID, ClientName: req.client.Name, RedirectURI: req.redirectURI,
		CodeChallenge: req.challenge, Scope: oauth.NarrowScope(req.scope, r.PostForm.Get("suggest_cards") == "1"), Resource: req.resource,
	}, time.Now())
	switch {
	case err == nil:
	case errors.Is(err, oauth.ErrBusy):
		o.redirect(w, r, req, url.Values{"error": {"temporarily_unavailable"}})
		return
	case errors.Is(err, oauth.ErrInvalidRequest):
		o.redirect(w, r, req, url.Values{"error": {"invalid_request"}, "error_description": {"invalid code_challenge"}})
		return
	default:
		slog.ErrorContext(r.Context(), "failed to authorize oauth client", "user_id", userID, "client_id", req.client.ID, "error", err)
		o.redirect(w, r, req, url.Values{"error": {"server_error"}})
		return
	}
	slog.InfoContext(r.Context(), "oauth client authorized", "user_id", userID, "client_id", req.client.ID)
	o.redirect(w, r, req, url.Values{"code": {code}})
}

// formToken ties a consent form to the session that saw it and to the exact
// request, so another site cannot submit consent for the learner.
func (o *oauthServer) formToken(sessionID string, req authorizeRequest) string {
	mac := hmac.New(sha256.New, o.formKey)
	for _, part := range []string{sessionID, req.client.ID, req.redirectURI, req.challenge, req.scope, req.resource, req.state} {
		mac.Write([]byte(part))
		mac.Write([]byte{0})
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// handleToken serves the token endpoint. Public clients name themselves
// with client_id; private_key_jwt clients sign a client assertion.
func (o *oauthServer) handleToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if !o.admit(r) {
		writeOAuthError(w, http.StatusTooManyRequests, "slow_down", "too many requests")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthFormLimit)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "the body must be a form")
		return
	}
	form := r.PostForm
	grantType := form.Get("grant_type")
	if grantType != "authorization_code" && grantType != "refresh_token" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	now := time.Now()
	clientID, ok := o.authenticate(w, r, form, now)
	if !ok {
		return
	}
	var (
		set oauth.TokenSet
		err error
	)
	if grantType == "authorization_code" {
		set, err = o.service.Exchange(r.Context(), oauth.ExchangeRequest{
			Code: form.Get("code"), CodeVerifier: form.Get("code_verifier"), ClientID: clientID,
			RedirectURI: form.Get("redirect_uri"), Resource: form.Get("resource"),
		}, now)
	} else {
		set, err = o.service.Refresh(r.Context(), oauth.RefreshRequest{
			RefreshToken: form.Get("refresh_token"), ClientID: clientID, Scope: form.Get("scope"), Resource: form.Get("resource"),
		}, now)
	}
	switch {
	case err == nil:
	case errors.Is(err, oauth.ErrInvalidRequest):
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "a required parameter is missing")
		return
	case errors.Is(err, oauth.ErrInvalidGrant):
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "the code or refresh token is invalid, expired or used")
		return
	case errors.Is(err, oauth.ErrInvalidScope):
		writeOAuthError(w, http.StatusBadRequest, "invalid_scope", "only progress:read and cards:suggest are offered")
		return
	case errors.Is(err, oauth.ErrInvalidTarget):
		writeOAuthError(w, http.StatusBadRequest, "invalid_target", "unknown resource")
		return
	default:
		slog.ErrorContext(r.Context(), "failed to issue oauth tokens", "client_id", clientID, "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  set.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    int(set.ExpiresIn / time.Second),
		"refresh_token": set.RefreshToken,
		"scope":         set.Scope,
	})
}

// handleRevoke serves RFC 7009 token revocation. Unknown tokens still get
// 200, so the endpoint does not reveal which tokens exist. Holding a token
// is enough to revoke it, so a client assertion is checked only when the
// client sends one.
func (o *oauthServer) handleRevoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !o.admit(r) {
		writeOAuthError(w, http.StatusTooManyRequests, "slow_down", "too many requests")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthFormLimit)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("token") == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "token is required")
		return
	}
	clientID := r.PostForm.Get("client_id")
	if r.PostForm.Get("client_assertion") != "" || r.PostForm.Get("client_assertion_type") != "" {
		var ok bool
		if clientID, ok = o.authenticate(w, r, r.PostForm, time.Now()); !ok {
			return
		}
	}
	if err := o.service.Revoke(r.Context(), r.PostForm.Get("token"), clientID); err != nil {
		slog.ErrorContext(r.Context(), "failed to revoke oauth token", "error", err)
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "")
		return
	}
	w.WriteHeader(http.StatusOK)
}

// authenticate checks a request's client authentication, answering it with
// an error when that fails.
func (o *oauthServer) authenticate(w http.ResponseWriter, r *http.Request, form url.Values, now time.Time) (string, bool) {
	clientID, err := o.authenticateClient(r.Context(), form, now)
	switch {
	case err == nil:
		return clientID, true
	case errors.Is(err, errReplayFull):
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "")
	default:
		slog.InfoContext(r.Context(), "oauth client authentication failed", "client_id", form.Get("client_id"), "error", err)
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
	}
	return "", false
}

func writeOAuthError(w http.ResponseWriter, status int, code, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]string{"error": code}
	if description != "" {
		body["error_description"] = description
	}
	_ = json.NewEncoder(w).Encode(body)
}
