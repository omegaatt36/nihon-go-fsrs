package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// clientMetadataLimit bounds a client metadata document; real ones are a
	// few hundred bytes.
	clientMetadataLimit = 64 << 10
	// clientCacheTTL is how long a fetched document is trusted, so a burst of
	// sign-ins does not refetch it every time.
	clientCacheTTL = 10 * time.Minute
	// clientStaleTTL is how long a cached document still stands in when a
	// refetch fails, so a short outage at the app's host does not break
	// token refreshes.
	clientStaleTTL  = 24 * time.Hour
	clientCacheSize = 256
)

var (
	// errClientNotAllowed means the client ID's host is not on the
	// deployment's list of apps that may sign in.
	errClientNotAllowed = errors.New("oauth client host is not allowed")
	// errClientInvalid means the client ID or its metadata document is
	// unusable.
	errClientInvalid = errors.New("invalid oauth client")
)

// DefaultOAuthClientHosts are the hosts whose apps may sign in when the
// deployment names none: Claude (claude.ai, Claude Code) and ChatGPT.
var DefaultOAuthClientHosts = []string{"claude.ai", "chatgpt.com", "openai.com"}

// oauthClient is an app as its client metadata document describes it.
type oauthClient struct {
	ID           string
	Name         string
	Host         string
	RedirectURIs []string
	// AuthMethods are the token endpoint authentication methods the client
	// may use here: the ones it declared that this server also accepts.
	AuthMethods []string
	// Keys are where a private_key_jwt client's signing keys are.
	Keys clientKeySet
}

// allowsRedirect reports whether uri is one of the client's redirect URIs.
// A loopback URI matches on any port, as native apps pick a free one at sign
// in (RFC 8252, section 7.3).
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

// secureOrLoopback reports whether u is HTTPS, or plain HTTP to this machine.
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

// clientResolver turns a client ID, the URL of a client metadata document,
// into the app it describes. Only hosts on the deployment's list are
// fetched, so a stranger cannot put a look-alike app on the consent page.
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

// newClientResolver allows the given hosts; "*" allows any public host.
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

// parseClientMetadata checks a client ID metadata document: it must name
// itself, offer a client authentication method this server accepts, and
// list redirect URIs that are HTTPS or loopback. A client that may use
// private_key_jwt must say where its keys are.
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

// fetchClientMetadata downloads a client metadata document or a client's
// JSON Web Key Set. It follows no
// redirects and connects only to public addresses, so a client ID cannot
// make the server reach into its own network.
func fetchClientMetadata(ctx context.Context, rawURL string) ([]byte, error) {
	dialer := &net.Dialer{Timeout: 3 * time.Second, Control: publicAddressOnly}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 3 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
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

// sharedAddressSpace is carrier-grade NAT (RFC 6598), which overlay networks
// such as Tailscale use for private hosts.
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// publicAddressOnly refuses connections to loopback, private, link-local,
// shared and other non-public addresses.
func publicAddressOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	addr := ap.Addr().Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || sharedAddressSpace.Contains(addr) {
		return fmt.Errorf("refusing to connect to non-public address %s", addr)
	}
	return nil
}
