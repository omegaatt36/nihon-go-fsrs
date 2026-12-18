package webapp

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	authMethodNone          = "none"
	authMethodPrivateKeyJWT = "private_key_jwt"
	clientAssertionType     = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

	// assertionClockSkew tolerates clocks that disagree a little.
	assertionClockSkew = time.Minute
	// assertionMaxLifetime bounds how far ahead an assertion may expire, and
	// so how long its jti has to be remembered.
	assertionMaxLifetime = time.Hour
	// assertionReplayLimit bounds the remembered jti values; real clients
	// sign one assertion per token request.
	assertionReplayLimit = 10000
	assertionMaxJTI      = 256
	// jwksRefetchAfter keeps an unknown kid from refetching the key set on
	// every request, while still picking up a rotated key quickly.
	jwksRefetchAfter = time.Minute
	jwksMaxKeys      = 20
	rsaMinBits       = 2048
)

// supportedAuthMethods are the token endpoint authentication methods this
// server accepts, in the order its metadata lists them.
var supportedAuthMethods = []string{authMethodNone, authMethodPrivateKeyJWT}

// supportedAssertionAlgs are the client assertion signatures this server
// checks with the standard library.
var supportedAssertionAlgs = []string{"ES256", "PS256", "RS256"}

var (
	// errClientAuth means the token request's client authentication failed.
	errClientAuth = errors.New("client authentication failed")
	// errReplayFull means too many assertions are being remembered to take
	// another.
	errReplayFull = errors.New("too many client assertions in flight")
)

// clientKeySet describes where a private_key_jwt client's public keys are:
// a JWKS URL on the client's own host, or keys inline in its metadata.
type clientKeySet struct {
	URI    string
	Inline []publicJWK
	// Alg is the one signature algorithm the client declared, if it did.
	Alg string
}

// publicJWK is one usable signing key from a JSON Web Key Set.
type publicJWK struct {
	ID  string
	Alg string
	Key crypto.PublicKey
}

// clientAuthMethods turns a client's declared methods into the ones this
// server accepts. The plural list says what the client can use and the
// singular field what it prefers; a client that declares neither is public.
func clientAuthMethods(preferred string, declared []string) []string {
	all := slices.Clone(declared)
	if preferred != "" {
		all = append(all, preferred)
	}
	if len(all) == 0 {
		return []string{authMethodNone}
	}
	var methods []string
	for _, m := range supportedAuthMethods {
		if slices.Contains(all, m) {
			methods = append(methods, m)
		}
	}
	return methods
}

// parseClientKeySet checks the keys of a private_key_jwt client. A JWKS URL
// must be HTTPS on the client ID's own host, so the host list that guards
// metadata fetches guards key fetches too.
func parseClientKeySet(host, jwksURI string, inline json.RawMessage, alg string) (clientKeySet, error) {
	if alg != "" && !slices.Contains(supportedAssertionAlgs, alg) {
		return clientKeySet{}, fmt.Errorf("signing algorithm %q is not supported", alg)
	}
	hasInline := len(inline) > 0 && string(inline) != "null"
	switch {
	case jwksURI != "" && hasInline:
		return clientKeySet{}, errors.New("both jwks_uri and jwks are set")
	case jwksURI != "":
		u, err := url.Parse(jwksURI)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !strings.EqualFold(u.Hostname(), host) {
			return clientKeySet{}, fmt.Errorf("jwks_uri %q must be https on %s", jwksURI, host)
		}
		return clientKeySet{URI: jwksURI, Alg: alg}, nil
	case hasInline:
		keys, err := parseJWKS(inline)
		if err != nil {
			return clientKeySet{}, err
		}
		return clientKeySet{Inline: keys, Alg: alg}, nil
	default:
		return clientKeySet{}, errors.New("no jwks_uri or jwks")
	}
}

// parseJWKS reads the signing keys of a JSON Web Key Set (RFC 7517). Keys
// this server cannot use, such as encryption keys, are skipped.
func parseJWKS(body []byte) ([]publicJWK, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("decode jwks: %w", err)
	}
	if len(set.Keys) > jwksMaxKeys {
		return nil, fmt.Errorf("jwks has %d keys, more than %d", len(set.Keys), jwksMaxKeys)
	}
	var keys []publicJWK
	for _, k := range set.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		var key crypto.PublicKey
		switch k.Kty {
		case "RSA":
			n, errN := base64.RawURLEncoding.DecodeString(k.N)
			e, errE := base64.RawURLEncoding.DecodeString(k.E)
			if errN != nil || errE != nil || len(e) == 0 || len(e) > 4 {
				continue
			}
			pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
			if pub.N.BitLen() < rsaMinBits || pub.E < 3 || pub.E%2 == 0 {
				continue
			}
			key = pub
		case "EC":
			x, errX := base64.RawURLEncoding.DecodeString(k.X)
			y, errY := base64.RawURLEncoding.DecodeString(k.Y)
			if k.Crv != "P-256" || errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
				continue
			}
			pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
			if err != nil {
				continue
			}
			key = pub
		default:
			continue
		}
		keys = append(keys, publicJWK{ID: k.Kid, Alg: k.Alg, Key: key})
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks has no usable signing key")
	}
	return keys, nil
}

// clientAssertion is a parsed private_key_jwt assertion (RFC 7523) whose
// signature has not been checked yet.
type clientAssertion struct {
	alg, kid  string
	signed    []byte
	signature []byte
	claims    assertionClaims
}

type assertionClaims struct {
	Issuer    string          `json:"iss"`
	Subject   string          `json:"sub"`
	Audience  json.RawMessage `json:"aud"`
	ExpiresAt *float64        `json:"exp"`
	IssuedAt  *float64        `json:"iat"`
	NotBefore *float64        `json:"nbf"`
	ID        string          `json:"jti"`
}

func parseClientAssertion(raw string) (clientAssertion, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return clientAssertion{}, errors.New("assertion is not a signed JWT")
	}
	var header struct {
		Alg  string          `json:"alg"`
		Kid  string          `json:"kid"`
		Crit json.RawMessage `json:"crit"`
	}
	if err := decodeJWTPart(parts[0], &header); err != nil {
		return clientAssertion{}, fmt.Errorf("assertion header: %w", err)
	}
	if len(header.Crit) > 0 {
		return clientAssertion{}, errors.New("assertion has critical header parameters")
	}
	if !slices.Contains(supportedAssertionAlgs, header.Alg) {
		return clientAssertion{}, fmt.Errorf("assertion algorithm %q is not supported", header.Alg)
	}
	var claims assertionClaims
	if err := decodeJWTPart(parts[1], &claims); err != nil {
		return clientAssertion{}, fmt.Errorf("assertion claims: %w", err)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return clientAssertion{}, fmt.Errorf("assertion signature: %w", err)
	}
	return clientAssertion{
		alg: header.Alg, kid: header.Kid, claims: claims,
		signed: []byte(parts[0] + "." + parts[1]), signature: signature,
	}, nil
}

func decodeJWTPart(part string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// audiences reads aud, which RFC 7519 allows as a string or a list.
func (c assertionClaims) audiences() []string {
	var one string
	if err := json.Unmarshal(c.Audience, &one); err == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(c.Audience, &many)
	return many
}

// checkClaims applies RFC 7523 section 3: the client is both issuer and
// subject, the assertion is meant for this server, it is current, and it
// carries a jti to stop replays.
func (a clientAssertion) checkClaims(clientID string, audiences []string, now time.Time) error {
	c := a.claims
	if c.Issuer != clientID || c.Subject != clientID {
		return errors.New("iss and sub must both be the client ID")
	}
	if !slices.ContainsFunc(c.audiences(), func(aud string) bool { return slices.Contains(audiences, aud) }) {
		return errors.New("aud does not name this server")
	}
	if c.ExpiresAt == nil {
		return errors.New("exp is missing")
	}
	exp := unixTime(*c.ExpiresAt)
	if !now.Before(exp.Add(assertionClockSkew)) {
		return errors.New("assertion has expired")
	}
	if exp.After(now.Add(assertionMaxLifetime)) {
		return errors.New("assertion expires too far ahead")
	}
	if c.NotBefore != nil && unixTime(*c.NotBefore).After(now.Add(assertionClockSkew)) {
		return errors.New("assertion is not valid yet")
	}
	if c.IssuedAt != nil && unixTime(*c.IssuedAt).After(now.Add(assertionClockSkew)) {
		return errors.New("assertion was issued in the future")
	}
	if c.ID == "" || len(c.ID) > assertionMaxJTI {
		return errors.New("jti is missing or too long")
	}
	return nil
}

// unixTime reads a NumericDate claim. Values outside year 0 to a few
// thousand years ahead are clamped, which every check then refuses.
func unixTime(seconds float64) time.Time {
	const maxSeconds = 1 << 36
	switch {
	case math.IsNaN(seconds) || seconds < 0:
		seconds = 0
	case seconds > maxSeconds:
		seconds = maxSeconds
	}
	return time.Unix(int64(seconds), 0)
}

// verify checks the signature with one of keys: the key with the
// assertion's kid, or any key when the assertion names none.
func (a clientAssertion) verify(keys []publicJWK) bool {
	for _, k := range keys {
		if a.kid != "" && k.ID != a.kid || k.Alg != "" && k.Alg != a.alg {
			continue
		}
		if verifySignature(a.alg, k.Key, a.signed, a.signature) {
			return true
		}
	}
	return false
}

func verifySignature(alg string, key crypto.PublicKey, signed, signature []byte) bool {
	digest := sha256.Sum256(signed)
	switch pub := key.(type) {
	case *rsa.PublicKey:
		switch alg {
		case "RS256":
			return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], signature) == nil
		case "PS256":
			return rsa.VerifyPSS(pub, crypto.SHA256, digest[:], signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
		}
	case *ecdsa.PublicKey:
		// JWS carries an ECDSA signature as r and s, 32 bytes each
		// (RFC 7518, section 3.4).
		if alg != "ES256" || len(signature) != 64 {
			return false
		}
		r := new(big.Int).SetBytes(signature[:32])
		s := new(big.Int).SetBytes(signature[32:])
		return ecdsa.Verify(pub, digest[:], r, s)
	}
	return false
}

// assertionReplay remembers each assertion's jti until it expires, so a
// captured assertion cannot be sent again.
type assertionReplay struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newAssertionReplay() *assertionReplay {
	return &assertionReplay{seen: map[string]time.Time{}}
}

// remember records the jti and reports whether it is new.
func (r *assertionReplay) remember(clientID, jti string, expiresAt, now time.Time) (bool, error) {
	key := clientID + "\x00" + jti
	r.mu.Lock()
	defer r.mu.Unlock()
	if until, ok := r.seen[key]; ok && now.Before(until) {
		return false, nil
	}
	if len(r.seen) >= assertionReplayLimit {
		for k, until := range r.seen {
			if !now.Before(until) {
				delete(r.seen, k)
			}
		}
		if len(r.seen) >= assertionReplayLimit {
			return false, errReplayFull
		}
	}
	r.seen[key] = expiresAt.Add(assertionClockSkew)
	return true, nil
}

// authenticateClient checks the client authentication of a token or
// revocation request and returns the client's ID. A request with a
// client_assertion is checked as private_key_jwt; one without is a public
// client, which its metadata must allow.
func (o *oauthServer) authenticateClient(ctx context.Context, form url.Values, now time.Time) (string, error) {
	assertionTypeValue, rawAssertion := form.Get("client_assertion_type"), form.Get("client_assertion")
	if assertionTypeValue == "" && rawAssertion == "" {
		clientID := form.Get("client_id")
		if clientID == "" {
			return "", fmt.Errorf("%w: client_id is missing", errClientAuth)
		}
		client, err := o.clients.resolve(ctx, clientID, now)
		if err != nil {
			return "", fmt.Errorf("%w: %w", errClientAuth, err)
		}
		if !slices.Contains(client.AuthMethods, authMethodNone) {
			return "", fmt.Errorf("%w: client must authenticate with %v", errClientAuth, client.AuthMethods)
		}
		return clientID, nil
	}
	if assertionTypeValue != clientAssertionType {
		return "", fmt.Errorf("%w: client_assertion_type %q is not supported", errClientAuth, assertionTypeValue)
	}
	assertion, err := parseClientAssertion(rawAssertion)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errClientAuth, err)
	}
	clientID := assertion.claims.Issuer
	if id := form.Get("client_id"); id != "" && id != clientID {
		return "", fmt.Errorf("%w: client_id does not match the assertion", errClientAuth)
	}
	client, err := o.clients.resolve(ctx, clientID, now)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errClientAuth, err)
	}
	if !slices.Contains(client.AuthMethods, authMethodPrivateKeyJWT) {
		return "", fmt.Errorf("%w: client did not register private_key_jwt", errClientAuth)
	}
	if client.Keys.Alg != "" && assertion.alg != client.Keys.Alg {
		return "", fmt.Errorf("%w: client signs with %s, not %s", errClientAuth, client.Keys.Alg, assertion.alg)
	}
	if err := assertion.checkClaims(clientID, o.assertionAudiences(), now); err != nil {
		return "", fmt.Errorf("%w: %w", errClientAuth, err)
	}
	keys, err := o.clients.keys(ctx, client.Keys, now, false)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errClientAuth, err)
	}
	if !assertion.verify(keys) {
		// The client may have rotated its key since the set was cached.
		if keys, err = o.clients.keys(ctx, client.Keys, now, true); err != nil || !assertion.verify(keys) {
			return "", fmt.Errorf("%w: signature does not verify", errClientAuth)
		}
	}
	fresh, err := o.replay.remember(clientID, assertion.claims.ID, unixTime(*assertion.claims.ExpiresAt), now)
	if err != nil {
		return "", err
	}
	if !fresh {
		return "", fmt.Errorf("%w: assertion was already used", errClientAuth)
	}
	return clientID, nil
}

// assertionAudiences are the aud values a client assertion may carry: the
// token endpoint, as RFC 7523 suggests, or the issuer identifier.
func (o *oauthServer) assertionAudiences() []string {
	return []string{o.issuer + oauthTokenPath, o.issuer, o.issuer + "/"}
}

type cachedKeys struct {
	keys      []publicJWK
	fetchedAt time.Time
}

// keys returns the client's signing keys. A fetched set is cached like the
// metadata document, including the stale copy used while a refetch fails;
// refresh refetches it once the cached copy is a minute old, for a client
// that has just rotated its key.
func (r *clientResolver) keys(ctx context.Context, set clientKeySet, now time.Time, refresh bool) ([]publicJWK, error) {
	if set.URI == "" {
		return set.Inline, nil
	}
	r.mu.Lock()
	cached, ok := r.keyCache[set.URI]
	r.mu.Unlock()
	fresh := ok && now.Before(cached.fetchedAt.Add(clientCacheTTL))
	if fresh && (!refresh || now.Before(cached.fetchedAt.Add(jwksRefetchAfter))) {
		return cached.keys, nil
	}
	body, err := r.fetch(ctx, set.URI)
	if err != nil {
		if ok && now.Before(cached.fetchedAt.Add(clientCacheTTL+clientStaleTTL)) {
			return cached.keys, nil
		}
		return nil, fmt.Errorf("fetch jwks: %w", err)
	}
	keys, err := parseJWKS(body)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.keyCache) >= clientCacheSize {
		clear(r.keyCache)
	}
	r.keyCache[set.URI] = cachedKeys{keys: keys, fetchedAt: now}
	return keys, nil
}
