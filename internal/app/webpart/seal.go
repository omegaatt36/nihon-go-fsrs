package webpart

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// Sealer keeps server state in a token the browser holds. The browser can
// neither read nor change it. The key is new at every start, so a restart voids
// the tokens handed out before.
type Sealer struct {
	key     [32]byte
	purpose []byte
}

// NewSealer returns a Sealer whose tokens open only for the same purpose.
func NewSealer(purpose string) *Sealer {
	s := &Sealer{purpose: []byte(purpose)}
	_, _ = rand.Read(s.key[:])
	return s
}

// Seal encrypts v, encoded as JSON.
func (s *Sealer) Seal(v any) (string, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encode token: %w", err)
	}
	aead, err := s.aead()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("token nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, payload, s.purpose)), nil
}

// Open decodes what Seal encrypted into v. It reports false for a token this
// Sealer did not make.
func (s *Sealer) Open(token string, v any) bool {
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	aead, err := s.aead()
	if err != nil || len(sealed) < aead.NonceSize() {
		return false
	}
	nonce, body := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	payload, err := aead.Open(nil, nonce, body, s.purpose)
	return err == nil && json.Unmarshal(payload, v) == nil
}

func (s *Sealer) aead() (cipher.AEAD, error) {
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return nil, fmt.Errorf("token cipher: %w", err)
	}
	return cipher.NewGCM(block)
}
