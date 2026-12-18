package webapp

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	testSignedClientID = "https://chatgpt.com/oauth/client.json"
	testSignedRedirect = "https://chatgpt.com/connector/oauth/test"
	testSignedJWKSURI  = "https://chatgpt.com/oauth/jwks.json"
)

// testSignedClientMetadata is shaped like ChatGPT's client metadata
// document: it prefers private_key_jwt with RS256 and also allows none.
var testSignedClientMetadata = `{"client_id":"` + testSignedClientID + `","client_name":"ChatGPT",` +
	`"redirect_uris":["` + testSignedRedirect + `"],"grant_types":["authorization_code","refresh_token"],` +
	`"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_methods_supported":["none","private_key_jwt"],` +
	`"token_endpoint_auth_signing_alg":"RS256","jwks_uri":"` + testSignedJWKSURI + `"}`

// testKeys are made once; an RSA key takes a moment to generate.
var testKeys = struct {
	rsa, rsaOther *rsa.PrivateKey
	ec            *ecdsa.PrivateKey
}{
	rsa:      mustRSAKey(),
	rsaOther: mustRSAKey(),
	ec:       mustECKey(),
}

func mustRSAKey() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
}

func mustECKey() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// jwk renders a public key as a JSON Web Key.
func jwk(kid string, key crypto.PublicKey) map[string]any {
	switch pub := key.(type) {
	case *rsa.PublicKey:
		return map[string]any{"kty": "RSA", "kid": kid, "use": "sig", "n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes())}
	case *ecdsa.PublicKey:
		raw, err := pub.Bytes()
		if err != nil {
			panic(err)
		}
		return map[string]any{"kty": "EC", "kid": kid, "crv": "P-256", "x": b64(raw[1:33]), "y": b64(raw[33:])}
	}
	panic("unknown key type")
}

func jwksJSON(t *testing.T, keys ...map[string]any) string {
	t.Helper()
	return mustJSON(t, map[string]any{"keys": keys})
}

// signAssertion signs claims as a client assertion with alg and kid.
func signAssertion(t *testing.T, alg, kid string, key crypto.Signer, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": alg, "typ": "JWT"}
	if kid != "" {
		header["kid"] = kid
	}
	signed := b64([]byte(mustJSON(t, header))) + "." + b64([]byte(mustJSON(t, claims)))
	digest := sha256.Sum256([]byte(signed))
	var sig []byte
	var err error
	switch alg {
	case "RS256":
		sig, err = rsa.SignPKCS1v15(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, digest[:])
	case "PS256":
		sig, err = rsa.SignPSS(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	case "ES256":
		var r, s *big.Int
		r, s, err = ecdsa.Sign(rand.Reader, key.(*ecdsa.PrivateKey), digest[:])
		if err == nil {
			sig = make([]byte, 64)
			r.FillBytes(sig[:32])
			s.FillBytes(sig[32:])
		}
	default:
		sig = []byte("x")
	}
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + b64(sig)
}

var jtiCounter int

// validAssertionClaims are valid claims for the signed test client, with a
// fresh jti each call.
func validAssertionClaims(now time.Time) map[string]any {
	jtiCounter++
	return map[string]any{
		"iss": testSignedClientID, "sub": testSignedClientID, "aud": testPublicURL + oauthTokenPath,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "jti": "jti-" + strconv.Itoa(jtiCounter),
	}
}

func withAssertion(form url.Values, assertion string) url.Values {
	form.Set("client_assertion_type", clientAssertionType)
	form.Set("client_assertion", assertion)
	return form
}

func newSignedClientHandler(t *testing.T) (*Handler, http.Handler, map[string]string) {
	t.Helper()
	docs := map[string]string{
		testClientID:       testClientMetadata,
		testSignedClientID: testSignedClientMetadata,
		testSignedJWKSURI:  jwksJSON(t, jwk("k1", &testKeys.rsa.PublicKey)),
	}
	h, routes, _ := newOAuthTestHandlerServing(t, docs)
	return h, routes, docs
}

func TestPrivateKeyJWTSignInFlow(t *testing.T) {
	_, routes, _ := newSignedClientHandler(t)
	loc := consentWith(t, routes, func(q url.Values) {
		q.Set("client_id", testSignedClientID)
		q.Set("redirect_uri", testSignedRedirect)
	}, "allow")
	code := loc.Query().Get("code")
	if code == "" {
		t.Fatalf("consent redirect %s has no code", loc)
	}

	sign := func() string {
		return signAssertion(t, "RS256", "k1", testKeys.rsa, validAssertionClaims(time.Now()))
	}
	status, body := tokenRequest(t, routes, withAssertion(url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {testCodeVerifier},
		"redirect_uri": {testSignedRedirect}, "resource": {testPublicURL + mcpPath},
	}, sign()))
	if status != http.StatusOK || body["token_type"] != "Bearer" {
		t.Fatalf("code exchange with a client assertion = %d %v", status, body)
	}
	access, _ := body["access_token"].(string)
	refresh, _ := body["refresh_token"].(string)
	if status, res := callTool(t, routes, access, "get_today", `{}`); status != http.StatusOK || res.IsError {
		t.Errorf("get_today with the OAuth token = %d %+v", status, res)
	}

	used := sign()
	refreshForm := func(assertion string) url.Values {
		return withAssertion(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {testSignedClientID}}, assertion)
	}
	status, body = tokenRequest(t, routes, refreshForm(used))
	if status != http.StatusOK {
		t.Fatalf("refresh with a client assertion = %d %v", status, body)
	}
	refresh, _ = body["refresh_token"].(string)
	if status, body := tokenRequest(t, routes, refreshForm(used)); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
		t.Errorf("replayed assertion = %d %v; want invalid_client", status, body)
	}

	req := httptest.NewRequest(http.MethodPost, oauthRevokePath, strings.NewReader(withAssertion(url.Values{"token": {refresh}}, sign()).Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke with a client assertion = %d %s", rec.Code, rec.Body)
	}
	if status, body := tokenRequest(t, routes, refreshForm(sign())); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Errorf("refresh after revoke = %d %v; want invalid_grant", status, body)
	}
}

func TestPrivateKeyJWTRefuses(t *testing.T) {
	_, routes, docs := newSignedClientHandler(t)
	docs[testSignedJWKSURI] = jwksJSON(t, jwk("k1", &testKeys.rsa.PublicKey), jwk("ec", &testKeys.ec.PublicKey))
	now := time.Now()
	claims := func(edit func(map[string]any)) map[string]any {
		c := validAssertionClaims(now)
		edit(c)
		return c
	}
	keep := func(map[string]any) {}
	tests := []struct {
		name string
		form url.Values
	}{
		{name: "other key", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsaOther, claims(keep)))},
		{name: "unknown kid", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k9", testKeys.rsa, claims(keep)))},
		{name: "algorithm the client did not declare", form: withAssertion(url.Values{}, signAssertion(t, "ES256", "ec", testKeys.ec, claims(keep)))},
		{name: "alg none", form: withAssertion(url.Values{}, signAssertion(t, "none", "k1", testKeys.rsa, claims(keep)))},
		{name: "expired", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { c["exp"] = now.Add(-2 * time.Minute).Unix() })))},
		{name: "no exp", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { delete(c, "exp") })))},
		{name: "expires too far ahead", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { c["exp"] = now.Add(24 * time.Hour).Unix() })))},
		{name: "not valid yet", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { c["nbf"] = now.Add(10 * time.Minute).Unix() })))},
		{name: "other audience", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { c["aud"] = "https://other.example/oauth/token" })))},
		{name: "sub is not the client", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { c["sub"] = "someone" })))},
		{name: "no jti", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) { delete(c, "jti") })))},
		{name: "client_id differs from iss", form: withAssertion(url.Values{"client_id": {testClientID}}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(keep)))},
		{name: "client that never registered keys", form: withAssertion(url.Values{}, signAssertion(t, "RS256", "k1", testKeys.rsa, claims(func(c map[string]any) {
			c["iss"], c["sub"] = testClientID, testClientID
		})))},
		{name: "wrong assertion type", form: url.Values{"client_assertion_type": {"urn:example"}, "client_assertion": {signAssertion(t, "RS256", "k1", testKeys.rsa, claims(keep))}}},
		{name: "not a JWT", form: withAssertion(url.Values{}, "abc")},
		{name: "no client at all", form: url.Values{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.form.Set("grant_type", "refresh_token")
			tt.form.Set("refresh_token", "ngr_unknown")
			if status, body := tokenRequest(t, routes, tt.form); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
				t.Errorf("token request = %d %v; want invalid_client", status, body)
			}
		})
	}

	t.Run("public client still works", func(t *testing.T) {
		form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"ngr_unknown"}, "client_id": {testClientID}}
		if status, body := tokenRequest(t, routes, form); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
			t.Errorf("public client with a bad refresh token = %d %v; want invalid_grant, not invalid_client", status, body)
		}
	})
	t.Run("client that requires a signature", func(t *testing.T) {
		docs[testSignedClientID] = strings.Replace(testSignedClientMetadata, `["none","private_key_jwt"]`, `["private_key_jwt"]`, 1)
		_, routes, _ := newOAuthTestHandlerServing(t, docs)
		form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"ngr_unknown"}, "client_id": {testSignedClientID}}
		if status, body := tokenRequest(t, routes, form); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
			t.Errorf("unsigned request from a private_key_jwt-only client = %d %v; want invalid_client", status, body)
		}
	})
}

func TestPrivateKeyJWTAlgorithms(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		alg string
		key crypto.Signer
	}{
		{alg: "RS256", key: testKeys.rsa},
		{alg: "PS256", key: testKeys.rsa},
		{alg: "ES256", key: testKeys.ec},
	} {
		t.Run(tt.alg, func(t *testing.T) {
			raw := signAssertion(t, tt.alg, "k", tt.key, validAssertionClaims(now))
			a, err := parseClientAssertion(raw)
			if err != nil {
				t.Fatal(err)
			}
			keys, err := parseJWKS([]byte(jwksJSON(t, jwk("k", tt.key.Public()))))
			if err != nil {
				t.Fatal(err)
			}
			if !a.verify(keys) {
				t.Errorf("%s assertion does not verify with its own key", tt.alg)
			}
			a.signed[len(a.signed)-1] ^= 1
			if a.verify(keys) {
				t.Errorf("%s assertion verifies after tampering", tt.alg)
			}
		})
	}
}

func TestPrivateKeyJWTPicksUpRotatedKey(t *testing.T) {
	h, _, docs := newSignedClientHandler(t)
	now := time.Now()
	form := func(kid string, key crypto.Signer, at time.Time) url.Values {
		return withAssertion(url.Values{}, signAssertion(t, "RS256", kid, key, validAssertionClaims(at)))
	}
	ctx := context.Background()
	if _, err := h.oauth.authenticateClient(ctx, form("k1", testKeys.rsa, now), now); err != nil {
		t.Fatalf("first key: %v", err)
	}
	docs[testSignedJWKSURI] = jwksJSON(t, jwk("k2", &testKeys.rsaOther.PublicKey))
	soon := now.Add(30 * time.Second)
	if _, err := h.oauth.authenticateClient(ctx, form("k2", testKeys.rsaOther, soon), soon); !errors.Is(err, errClientAuth) {
		t.Errorf("new key within a minute = %v; want the cached set to hold", err)
	}
	later := now.Add(2 * time.Minute)
	if _, err := h.oauth.authenticateClient(ctx, form("k2", testKeys.rsaOther, later), later); err != nil {
		t.Errorf("new key after a minute = %v; want a refetch", err)
	}
}

func TestParseClientKeys(t *testing.T) {
	base := `{"client_id":"` + testSignedClientID + `","redirect_uris":["` + testSignedRedirect + `"],"token_endpoint_auth_method":"private_key_jwt"`
	inline := jwksJSON(t, jwk("k1", &testKeys.rsa.PublicKey))
	tests := []struct {
		name        string
		doc         string
		ok          bool
		wantMethods []string
	}{
		{name: "ChatGPT", doc: testSignedClientMetadata, ok: true, wantMethods: []string{"none", "private_key_jwt"}},
		{name: "inline keys", doc: base + `,"jwks":` + inline + `}`, ok: true, wantMethods: []string{"private_key_jwt"}},
		{name: "keys on another host", doc: base + `,"jwks_uri":"https://evil.example/jwks.json"}`},
		{name: "plain http keys", doc: base + `,"jwks_uri":"http://chatgpt.com/oauth/jwks.json"}`},
		{name: "both key fields", doc: base + `,"jwks_uri":"` + testSignedJWKSURI + `","jwks":` + inline + `}`},
		{name: "unsupported algorithm", doc: base + `,"jwks_uri":"` + testSignedJWKSURI + `","token_endpoint_auth_signing_alg":"HS256"}`},
		{name: "secret methods dropped", doc: `{"client_id":"` + testSignedClientID + `","redirect_uris":["` + testSignedRedirect + `"],"token_endpoint_auth_methods_supported":["client_secret_basic","none"]}`, ok: true, wantMethods: []string{"none"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := parseClientMetadata(testSignedClientID, "chatgpt.com", []byte(tt.doc))
			if (err == nil) != tt.ok {
				t.Fatalf("parseClientMetadata = %v, want ok %v", err, tt.ok)
			}
			if tt.ok && mustJSON(t, client.AuthMethods) != mustJSON(t, tt.wantMethods) {
				t.Errorf("auth methods = %v, want %v", client.AuthMethods, tt.wantMethods)
			}
		})
	}
}

func TestParseJWKS(t *testing.T) {
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	enc := jwk("enc", &testKeys.rsa.PublicKey)
	enc["use"] = "enc"
	badCurve := jwk("p384", &testKeys.ec.PublicKey)
	badCurve["crv"] = "P-384"
	offCurve := jwk("off", &testKeys.ec.PublicKey)
	offCurve["y"] = b64(make([]byte, 32))

	keys, err := parseJWKS([]byte(jwksJSON(t, enc, jwk("small", &small.PublicKey), badCurve, offCurve, jwk("ok", &testKeys.ec.PublicKey))))
	if err != nil || len(keys) != 1 || keys[0].ID != "ok" {
		t.Errorf("parseJWKS kept %+v, %v; want only the usable key", keys, err)
	}
	if _, err := parseJWKS([]byte(jwksJSON(t, enc))); err == nil {
		t.Error("parseJWKS of a set with no signing key succeeded")
	}
	many := make([]map[string]any, jwksMaxKeys+1)
	for i := range many {
		many[i] = jwk("k", &testKeys.ec.PublicKey)
	}
	if _, err := parseJWKS([]byte(jwksJSON(t, many...))); err == nil {
		t.Error("parseJWKS of an oversized set succeeded")
	}
}

func TestAssertionReplay(t *testing.T) {
	r := newAssertionReplay()
	now := time.Now()
	exp := now.Add(time.Minute)
	if fresh, err := r.remember("c", "a", exp, now); !fresh || err != nil {
		t.Fatalf("first use = %v, %v", fresh, err)
	}
	if fresh, _ := r.remember("c", "a", exp, now); fresh {
		t.Error("second use of a jti counted as fresh")
	}
	if fresh, _ := r.remember("other", "a", exp, now); !fresh {
		t.Error("the same jti from another client counted as a replay")
	}
	for i := range assertionReplayLimit {
		_, _ = r.remember("fill", strconv.Itoa(i), exp, now)
	}
	if _, err := r.remember("c", "b", exp, now); !errors.Is(err, errReplayFull) {
		t.Errorf("remember while full = %v, want errReplayFull", err)
	}
	after := exp.Add(2 * assertionClockSkew)
	if fresh, err := r.remember("c", "b", after.Add(time.Minute), after); !fresh || err != nil {
		t.Errorf("remember once old entries expired = %v, %v", fresh, err)
	}
}

func TestOAuthMetadataOffersPrivateKeyJWT(t *testing.T) {
	_, routes, _ := newOAuthTestHandler(t)
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, authServerMetadataPath, nil))
	var doc struct {
		Methods []string `json:"token_endpoint_auth_methods_supported"`
		Algs    []string `json:"token_endpoint_auth_signing_alg_values_supported"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, doc.Methods) != `["none","private_key_jwt"]` || len(doc.Algs) == 0 {
		t.Errorf("metadata offers %v with %v", doc.Methods, doc.Algs)
	}
}
