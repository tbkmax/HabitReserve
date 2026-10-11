package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid or expired token")

type Claims struct {
	UserID  int64
	Expiry  int64
	Version int64
}

type tokenClaims struct {
	Subject string `json:"sub"`
	Expiry  int64  `json:"exp"`
	Version int64  `json:"ver,omitempty"`
}

type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl, now: time.Now}
}

func (m *TokenManager) TTL() time.Duration { return m.ttl }

// CSRFToken derives a purpose-separated token bound to one exact session
// token. It lets the public web application validate browser writes without
// keeping additional server-side session state.
func (m *TokenManager) CSRFToken(sessionToken string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte("csrf:v1\x00"))
	_, _ = mac.Write([]byte(sessionToken))
	return encode(mac.Sum(nil))
}

// ValidCSRFToken verifies a CSRF token without leaking comparison timing.
func (m *TokenManager) ValidCSRFToken(sessionToken, csrfToken string) bool {
	if sessionToken == "" || csrfToken == "" {
		return false
	}
	return hmac.Equal([]byte(m.CSRFToken(sessionToken)), []byte(csrfToken))
}

func (m *TokenManager) Create(userID int64) (string, error) {
	return m.CreateVersion(userID, 1)
}

func (m *TokenManager) CreateVersion(userID, version int64) (string, error) {
	if version < 1 {
		return "", ErrInvalidToken
	}
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, err := json.Marshal(tokenClaims{Subject: strconv.FormatInt(userID, 10), Expiry: m.now().Add(m.ttl).Unix(), Version: version})
	if err != nil {
		return "", err
	}
	unsigned := encode(header) + "." + encode(claims)
	return unsigned + "." + encode(m.sign(unsigned)), nil
}

func (m *TokenManager) Parse(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var header struct {
		Algorithm string `json:"alg"`
		Type      string `json:"typ"`
	}
	if json.Unmarshal(headerJSON, &header) != nil || header.Algorithm != "HS256" || header.Type != "JWT" {
		return Claims{}, ErrInvalidToken
	}
	unsigned := parts[0] + "." + parts[1]
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, m.sign(unsigned)) {
		return Claims{}, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var payloadClaims tokenClaims
	if json.Unmarshal(payload, &payloadClaims) != nil || payloadClaims.Expiry <= m.now().Unix() {
		return Claims{}, ErrInvalidToken
	}
	userID, err := strconv.ParseInt(payloadClaims.Subject, 10, 64)
	if err != nil || userID < 1 {
		return Claims{}, ErrInvalidToken
	}
	if payloadClaims.Version == 0 {
		payloadClaims.Version = 1
	} // tokens issued before the version rollout
	if payloadClaims.Version < 1 {
		return Claims{}, ErrInvalidToken
	}
	return Claims{UserID: userID, Expiry: payloadClaims.Expiry, Version: payloadClaims.Version}, nil
}

func (m *TokenManager) sign(value string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func encode(value []byte) string { return base64.RawURLEncoding.EncodeToString(value) }

func BearerToken(header string) (string, error) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", fmt.Errorf("%w: expected Bearer token", ErrInvalidToken)
	}
	return parts[1], nil
}
