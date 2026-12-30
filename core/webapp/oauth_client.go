package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/publicnet"
)

const (
	clientMetadataLimit = 64 << 10
	clientCacheTTL      = 10 * time.Minute
	clientStaleTTL      = 24 * time.Hour
	clientCacheSize     = 256
)

var (
	errClientNotAllowed = errors.New("oauth client host is not allowed")
	errClientInvalid    = errors.New("invalid oauth client")
)

// DefaultOAuthClientHosts are the hosts whose AI apps may connect unless the app names others.
var DefaultOAuthClientHosts = []string{"claude.ai", "chatgpt.com", "openai.com"}

type oauthClient struct {
	ID           string
	Name         string
	Host         string
	RedirectURIs []string
	AuthMethods  []string
	Keys         clientKeySet
}

// why: RFC 8252 7.3 — native apps pick a free loopback port at sign-in, so loopback redirects match on any port
func (c oauthClient) allowsRedirect(uri string) bool {
	for _, registered := range c.RedirectURIs {
		if uri == registered || sameLoopbackRedirect(uri, registered) {
			return true
		}
	}
	return false
}

func sameLoopbackRedirect(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || ua.Scheme != "http" || ub.Scheme != "http" || !isLoopbackHost(ua.Hostname()) {
		return false
	}
	return ua.Hostname() == ub.Hostname() && ua.EscapedPath() == ub.EscapedPath() && ua.RawQuery == ub.RawQuery
}

func secureOrLoopback(u *url.URL) bool {
	return u.Scheme == "https" || u.Scheme == "http" && isLoopbackHost(u.Hostname())
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

type clientResolver struct {
	hosts   map[string]bool
	anyHost bool
	fetch   func(ctx context.Context, rawURL string) ([]byte, error)

	mu       sync.Mutex
	cache    map[string]cachedClient
	keyCache map[string]cachedKeys
}

type cachedClient struct {
	client    oauthClient
	expiresAt time.Time
}

func newClientResolver(hosts []string, fetch func(ctx context.Context, rawURL string) ([]byte, error)) *clientResolver {
	r := &clientResolver{hosts: map[string]bool{}, fetch: fetch, cache: map[string]cachedClient{}, keyCache: map[string]cachedKeys{}}
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		switch h {
		case "":
		case "*":
			r.anyHost = true
		default:
			r.hosts[h] = true
		}
	}
	return r
}

func (r *clientResolver) resolve(ctx context.Context, clientID string, now time.Time) (oauthClient, error) {
	u, err := url.Parse(clientID)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.Path == "" || u.Path == "/" {
		return oauthClient{}, errClientInvalid
	}
	host := strings.ToLower(u.Hostname())
	if !r.anyHost && !r.hosts[host] {
		return oauthClient{}, errClientNotAllowed
	}
	r.mu.Lock()
	cached, ok := r.cache[clientID]
	r.mu.Unlock()
	if ok && now.Before(cached.expiresAt) {
		return cached.client, nil
	}

	body, err := r.fetch(ctx, clientID)
	if err != nil {
		if ok && now.Before(cached.expiresAt.Add(clientStaleTTL)) {
			return cached.client, nil
		}
		return oauthClient{}, fmt.Errorf("%w: fetch metadata: %w", errClientInvalid, err)
	}
	client, err := parseClientMetadata(clientID, host, body)
	if err != nil {
		return oauthClient{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) >= clientCacheSize {
		clear(r.cache)
	}
	r.cache[clientID] = cachedClient{client: client, expiresAt: now.Add(clientCacheTTL)}
	return client, nil
}

func parseClientMetadata(clientID, host string, body []byte) (oauthClient, error) {
	var doc struct {
		ClientID                 string          `json:"client_id"`
		ClientName               string          `json:"client_name"`
		RedirectURIs             []string        `json:"redirect_uris"`
		TokenEndpointAuthMethod  string          `json:"token_endpoint_auth_method"`
		TokenEndpointAuthMethods []string        `json:"token_endpoint_auth_methods_supported"`
		SigningAlg               string          `json:"token_endpoint_auth_signing_alg"`
		JWKSURI                  string          `json:"jwks_uri"`
		JWKS                     json.RawMessage `json:"jwks"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return oauthClient{}, fmt.Errorf("%w: decode metadata: %w", errClientInvalid, err)
	}
	if doc.ClientID != clientID {
		return oauthClient{}, fmt.Errorf("%w: metadata names client %q", errClientInvalid, doc.ClientID)
	}
	methods := clientAuthMethods(doc.TokenEndpointAuthMethod, doc.TokenEndpointAuthMethods)
	if len(methods) == 0 {
		return oauthClient{}, fmt.Errorf("%w: client authentication %q is not supported", errClientInvalid, doc.TokenEndpointAuthMethod)
	}
	var keys clientKeySet
	if slices.Contains(methods, authMethodPrivateKeyJWT) {
		var err error
		if keys, err = parseClientKeySet(host, doc.JWKSURI, doc.JWKS, doc.SigningAlg); err != nil {
			return oauthClient{}, fmt.Errorf("%w: %w", errClientInvalid, err)
		}
	}
	if len(doc.RedirectURIs) == 0 {
		return oauthClient{}, fmt.Errorf("%w: no redirect URIs", errClientInvalid)
	}
	for _, raw := range doc.RedirectURIs {
		u, err := url.Parse(raw)
		if err != nil || u.Fragment != "" || u.Host == "" || !secureOrLoopback(u) {
			return oauthClient{}, fmt.Errorf("%w: redirect URI %q", errClientInvalid, raw)
		}
	}
	return oauthClient{
		ID: clientID, Name: strings.TrimSpace(doc.ClientName), Host: host, RedirectURIs: doc.RedirectURIs,
		AuthMethods: methods, Keys: keys,
	}, nil
}

func fetchClientMetadata(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := publicnet.NewClient(5 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, clientMetadataLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > clientMetadataLimit {
		return nil, errors.New("metadata document too large")
	}
	return body, nil
}
