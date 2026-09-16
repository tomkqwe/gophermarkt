package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	errInvalidToken   = errors.New("invalid token")
	errRequiredSecret = errors.New("token secret is required")
)

// TokenManager issues and verifies signed authentication tokens.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenManager creates a token manager with the provided secret and TTL.
func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	return &TokenManager{
		secret: []byte(secret),
		ttl:    ttl,
		now:    time.Now,
	}
}

// Issue creates a signed token for a user.
func (m *TokenManager) Issue(userID int64) (string, error) {
	if strings.TrimSpace(string(m.secret)) == "" {
		return "", errRequiredSecret
	}
	payload := tokenPayload{
		UserID: userID,
		Exp:    m.now().Add(m.ttl).Unix(),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal token payload: %w", err)
	}

	encodedBody := base64.RawURLEncoding.EncodeToString(body)
	signature := m.sign(encodedBody)
	return encodedBody + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// Verify returns the user ID stored in a valid token.
func (m *TokenManager) Verify(token string) (int64, error) {
	if strings.TrimSpace(string(m.secret)) == "" {
		return 0, errInvalidToken
	}
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return 0, errInvalidToken
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, errInvalidToken
	}
	wantSignature := m.sign(parts[0])
	if subtle.ConstantTimeCompare(signature, wantSignature) != 1 {
		return 0, errInvalidToken
	}

	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, errInvalidToken
	}

	var payload tokenPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, errInvalidToken
	}
	if payload.UserID <= 0 {
		return 0, errInvalidToken
	}
	if payload.Exp <= m.now().Unix() {
		return 0, errInvalidToken
	}

	return payload.UserID, nil
}

func (m *TokenManager) sign(data string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

type tokenPayload struct {
	UserID int64 `json:"uid"`
	Exp    int64 `json:"exp"`
}
