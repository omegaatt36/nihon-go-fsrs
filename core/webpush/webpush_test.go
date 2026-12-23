package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The worked example in RFC 8291, section 5.
func TestEncryptMatchesTheStandardsExample(t *testing.T) {
	ephemeral, err := ecdh.P256().NewPrivateKey(decode(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		P256dh: decode(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   decode(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	got, err := encrypt(sub, []byte("When I grow up, I want to be a watermelon"), ephemeral, decode(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if encoded := base64.RawURLEncoding.EncodeToString(got); encoded != want {
		t.Errorf("encrypt() = %s, want %s", encoded, want)
	}
}

// browser is a subscriber that can read what it is sent.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, authSize)
	_, _ = rand.Read(auth)
	return browser{key: key, auth: auth}
}

func (b browser) subscription(endpoint string) Subscription {
	return Subscription{Endpoint: endpoint, P256dh: b.key.PublicKey().Bytes(), Auth: b.auth}
}

func (b browser) read(t *testing.T, body []byte) string {
	t.Helper()
	salt, serverKey, sealed := body[:16], body[21:86], body[86:]
	public, err := ecdh.P256().NewPublicKey(serverKey)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(public)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(serverKey), 32)
	contentKey, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(contentKey)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(plain), "\x02")
}

func newSender(t *testing.T, client *http.Client) *Sender {
	t.Helper()
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(key, "https://app.example", client)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSendReachesTheBrowserSigned(t *testing.T) {
	var body []byte
	var header http.Header
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header
		w.WriteHeader(http.StatusCreated)
	}))
	defer service.Close()
	s, b := newSender(t, service.Client()), newBrowser(t)
	if err := s.Send(t.Context(), b.subscription(service.URL+"/push/1"), []byte(`{"title":"復習"}`), time.Hour); err != nil {
		t.Fatal(err)
	}
	if got := b.read(t, body); got != `{"title":"復習"}` {
		t.Errorf("browser read %q", got)
	}
	if header.Get("TTL") != "3600" || header.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("headers = %v", header)
	}

	token, publicKey, ok := strings.Cut(strings.TrimPrefix(header.Get("Authorization"), "vapid t="), ", k=")
	if !ok || publicKey != s.PublicKey() {
		t.Fatalf("Authorization = %q", header.Get("Authorization"))
	}
	parts := strings.Split(token, ".")
	signature, digest := decode(t, parts[2]), sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decode(t, publicKey))
	if err != nil {
		t.Fatal(err)
	}
	if !ecdsa.Verify(public, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Error("the token's signature does not match the key beside it")
	}
	var claims struct {
		Audience string `json:"aud"`
		Subject  string `json:"sub"`
		Expires  int64  `json:"exp"`
	}
	if err := json.Unmarshal(decode(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if left := time.Until(time.Unix(claims.Expires, 0)); claims.Audience != service.URL || claims.Subject != "https://app.example" || left <= 0 || left > 24*time.Hour {
		t.Errorf("claims = %+v", claims)
	}
}

func TestSendTellsGoneFromFailed(t *testing.T) {
	for status, gone := range map[int]bool{http.StatusNotFound: true, http.StatusGone: true, http.StatusForbidden: false, http.StatusTooManyRequests: false, http.StatusInternalServerError: false} {
		service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := newSender(t, service.Client()).Send(t.Context(), newBrowser(t).subscription(service.URL), []byte("hi"), time.Hour)
		service.Close()
		if err == nil || errors.Is(err, ErrGone) != gone {
			t.Errorf("status %d: error = %v, want gone %v", status, err, gone)
		}
	}
}

func TestSendKeepsTheEndpointOutOfErrors(t *testing.T) {
	service := httptest.NewTLSServer(http.NotFoundHandler())
	client := service.Client()
	service.Close()
	err := newSender(t, client).Send(t.Context(), newBrowser(t).subscription(service.URL+"/secret-device"), []byte("hi"), time.Hour)
	if err == nil || strings.Contains(err.Error(), "secret-device") {
		t.Errorf("error = %v, want one that does not name the device", err)
	}
}

func TestSendRefusesLargePayloads(t *testing.T) {
	s, sub := newSender(t, http.DefaultClient), newBrowser(t).subscription("https://push.example/1")
	if err := s.Send(t.Context(), sub, make([]byte, maxPayload+1), time.Hour); err == nil {
		t.Error("a payload over the limit was sent")
	}
}

func TestValidateSubscription(t *testing.T) {
	good := newBrowser(t).subscription("https://push.example/1")
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Subscription){
		"plain HTTP":   func(s *Subscription) { s.Endpoint = "http://push.example/1" },
		"no endpoint":  func(s *Subscription) { s.Endpoint = "" },
		"short key":    func(s *Subscription) { s.P256dh = s.P256dh[:64] },
		"short secret": func(s *Subscription) { s.Auth = s.Auth[:8] },
	} {
		sub := good
		edit(&sub)
		if sub.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
