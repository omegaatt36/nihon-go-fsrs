// Package webpush sends encrypted notifications to browsers through the push
// service each browser names: message encryption by RFC 8291, server
// identification (VAPID) by RFC 8292.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	saltSize   = 16
	authSize   = 16
	recordSize = 4096
	// maxPayload is what fits in the one record a push message may have, after
	// its header, padding delimiter and authentication tag.
	maxPayload = recordSize - saltSize - 4 - 1 - 65 - 1 - 16
	// tokenLifetime stays under the 24 hours push services accept.
	tokenLifetime = 12 * time.Hour
)

// ErrGone means the browser dropped the subscription: the app was removed or
// notifications were turned off. It will never work again.
var ErrGone = errors.New("webpush: subscription is gone")

// Subscription is where one browser receives notifications, as its
// PushSubscription describes itself.
type Subscription struct {
	// Endpoint is an address at the browser maker's push service.
	Endpoint string
	// P256dh is the browser's public key, an uncompressed P-256 point.
	P256dh []byte
	// Auth is the secret shared with the browser.
	Auth []byte
}

// Validate checks a subscription that came from a browser.
func (s Subscription) Validate() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("webpush: endpoint must be an https URL")
	}
	if _, err := ecdh.P256().NewPublicKey(s.P256dh); err != nil {
		return fmt.Errorf("webpush: browser key: %w", err)
	}
	if len(s.Auth) != authSize {
		return fmt.Errorf("webpush: auth secret has %d bytes, want %d", len(s.Auth), authSize)
	}
	return nil
}

// NewKey makes the private key that identifies a server to push services.
// Browsers tie each subscription to it, so a server must keep the one it has.
func NewKey() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: make key: %w", err)
	}
	return key.Bytes()
}

// Sender sends notifications as one server.
type Sender struct {
	key       *ecdsa.PrivateKey
	publicKey string
	subject   string
	client    *http.Client
	now       func() time.Time
}

// New returns a sender for the server that key identifies. subject is an https
// or mailto URL where a push service can reach whoever runs it. client makes
// requests to addresses that browsers chose, so it should refuse private ones.
func New(key []byte, subject string, client *http.Client) (*Sender, error) {
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), key)
	if err != nil {
		return nil, fmt.Errorf("webpush: read key: %w", err)
	}
	public, err := private.PublicKey.Bytes()
	if err != nil {
		return nil, fmt.Errorf("webpush: read key: %w", err)
	}
	return &Sender{key: private, publicKey: base64.RawURLEncoding.EncodeToString(public), subject: subject, client: client, now: time.Now}, nil
}

// PublicKey is what a browser needs as applicationServerKey to subscribe.
func (s *Sender) PublicKey() string { return s.publicKey }

// Send delivers payload to one browser. The push service keeps it for up to ttl
// while the device is offline. It returns ErrGone for a subscription to forget.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, ttl time.Duration) error {
	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("webpush: make message key: %w", err)
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("webpush: make salt: %w", err)
	}
	body, err := encrypt(sub, payload, ephemeral, salt)
	if err != nil {
		return err
	}
	authorization, err := s.authorize(sub.Endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webpush: request: %w", err)
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("webpush: send: %w", redact(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		reason, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("webpush: %s answered %d %q", req.URL.Host, resp.StatusCode, reason)
	}
	return nil
}

// redact drops the address from err: whoever knows an endpoint can address the
// device, so it stays out of logs.
func redact(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

// encrypt seals payload for sub in the single aes128gcm record RFC 8291 allows.
func encrypt(sub Subscription, payload []byte, ephemeral *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(payload) > maxPayload {
		return nil, fmt.Errorf("webpush: payload has %d bytes, limit is %d", len(payload), maxPayload)
	}
	browserKey, err := ecdh.P256().NewPublicKey(sub.P256dh)
	if err != nil {
		return nil, fmt.Errorf("webpush: browser key: %w", err)
	}
	shared, err := ephemeral.ECDH(browserKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: agree on key: %w", err)
	}
	serverKey := ephemeral.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(sub.P256dh) + string(serverKey)
	secret, err := hkdf.Key(sha256.New, shared, sub.Auth, info, 32)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive secret: %w", err)
	}
	contentKey, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive content key: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive nonce: %w", err)
	}
	block, err := aes.NewCipher(contentKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: content key: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webpush: content key: %w", err)
	}
	message := append([]byte(nil), salt...)
	message = binary.BigEndian.AppendUint32(message, recordSize)
	message = append(message, byte(len(serverKey)))
	message = append(message, serverKey...)
	// 0x02 marks the last record and ends the padding, of which there is none.
	return gcm.Seal(message, nonce, append(append([]byte(nil), payload...), 0x02), nil), nil
}

// authorize signs a VAPID token for the push service behind endpoint.
func (s *Sender) authorize(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("webpush: endpoint is not a URL")
	}
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": s.now().Add(tokenLifetime).Unix(),
		"sub": s.subject,
	})
	if err != nil {
		return "", fmt.Errorf("webpush: token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(token))
	r, sig, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	if err != nil {
		return "", fmt.Errorf("webpush: sign token: %w", err)
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	sig.FillBytes(signature[32:])
	return "vapid t=" + token + "." + base64.RawURLEncoding.EncodeToString(signature) + ", k=" + s.publicKey, nil
}
