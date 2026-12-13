package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// NewToken returns a random token with 130 bits of entropy, for sessions
// and password reset links.
func NewToken() string { return rand.Text() }

// HashToken returns the SHA-256 of a token. Only hashes are stored, so a
// leaked database holds no usable tokens.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ErrInvalidToken is returned for a guest token that is malformed, forged
// or expired.
var ErrInvalidToken = errors.New("auth: invalid token")

// Guest is the identity carried by a guest token: a display name at one
// table. Guests have no account; the token is all there is.
type Guest struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Table   string    `json:"table"`
	Expires time.Time `json:"exp"`
}

// Signer issues and checks guest tokens with an HMAC key.
type Signer struct {
	key []byte
}

// NewSigner returns a Signer that uses key.
func NewSigner(key []byte) *Signer { return &Signer{key: key} }

var b64url = base64.RawURLEncoding

// GuestToken returns a signed token for g: base64url(JSON) "." base64url(MAC).
func (s *Signer) GuestToken(g Guest) string {
	payload, _ := json.Marshal(g)
	body := b64url.EncodeToString(payload)
	return body + "." + b64url.EncodeToString(s.mac(body))
}

// ParseGuest checks a guest token's signature and expiry.
func (s *Signer) ParseGuest(token string, now time.Time) (Guest, error) {
	var g Guest
	body, sig, ok := strings.Cut(token, ".")
	if !ok {
		return g, ErrInvalidToken
	}
	mac, err := b64url.DecodeString(sig)
	if err != nil || !hmac.Equal(mac, s.mac(body)) {
		return g, ErrInvalidToken
	}
	payload, err := b64url.DecodeString(body)
	if err != nil || json.Unmarshal(payload, &g) != nil {
		return g, ErrInvalidToken
	}
	if now.After(g.Expires) {
		return g, ErrInvalidToken
	}
	return g, nil
}

func (s *Signer) mac(body string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte("guest:" + body))
	return h.Sum(nil)
}
