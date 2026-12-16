package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	GuestCookieName = "flow_checkout_session"
	AdminCookieName = "flow_admin_session"
	GuestSessionTTL = 24 * time.Hour
	AdminSessionTTL = 8 * time.Hour
	ReceiptTokenTTL = 7 * 24 * time.Hour
)

var (
	ErrInvalidSession = errors.New("invalid or expired session token")
)

// SessionManager signs and verifies HMAC-SHA256 guest, admin, and receipt download tokens.
type SessionManager struct {
	guestKey      []byte
	adminKey      []byte
	receiptKey    []byte
	adminPassword string
	nowFn         func() time.Time
}

// NewSessionManager creates a SessionManager with domain-separated HMAC keys.
func NewSessionManager(secret string, adminPassword string) (*SessionManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("session secret must be at least 32 bytes")
	}
	guestMac := sha256.Sum256([]byte("guest-session:" + secret))
	adminMac := sha256.Sum256([]byte("admin-session:" + secret))
	receiptMac := sha256.Sum256([]byte("receipt-download:" + secret))
	return &SessionManager{
		guestKey:      guestMac[:],
		adminKey:      adminMac[:],
		receiptKey:    receiptMac[:],
		adminPassword: adminPassword,
		nowFn:         time.Now,
	}, nil
}

// GenerateGuestSession creates a new random guest session ID, its signed cookie value, and SHA-256 owner hash.
func (m *SessionManager) GenerateGuestSession() (cookieValue string, ownerHash string, err error) {
	rawID, err := randomHex(16)
	if err != nil {
		return "", "", err
	}
	exp := m.nowFn().Add(GuestSessionTTL).Unix()
	payload := fmt.Sprintf("g.%s.%d", rawID, exp)
	sig := signPayload(m.guestKey, payload)
	return payload + "." + sig, HashSessionID(rawID), nil
}

// VerifyGuestSession validates the signed guest cookie and returns the SHA-256 owner_session_hash.
func (m *SessionManager) VerifyGuestSession(cookieValue string) (string, error) {
	parts := strings.Split(cookieValue, ".")
	if len(parts) != 4 || parts[0] != "g" {
		return "", ErrInvalidSession
	}
	rawID, expStr, sig := parts[1], parts[2], parts[3]
	if len(rawID) < 16 {
		return "", ErrInvalidSession
	}
	payload := parts[0] + "." + rawID + "." + expStr
	expectedSig := signPayload(m.guestKey, payload)
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return "", ErrInvalidSession
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || m.nowFn().Unix() > expUnix {
		return "", ErrInvalidSession
	}
	return HashSessionID(rawID), nil
}

// VerifyAdminPassword checks a supplied password against ADMIN_PASSWORD using constant-time comparison.
func (m *SessionManager) VerifyAdminPassword(candidate string) (configured bool, valid bool) {
	if m.adminPassword == "" {
		return false, false
	}
	// Hash both sides to fixed 32-byte digests so constant-time comparison never leaks length.
	expectedDigest := sha256.Sum256([]byte(m.adminPassword))
	candidateDigest := sha256.Sum256([]byte(candidate))
	return true, subtle.ConstantTimeCompare(expectedDigest[:], candidateDigest[:]) == 1
}

// GenerateAdminSession issues a signed admin session cookie value.
func (m *SessionManager) GenerateAdminSession() (string, error) {
	nonce, err := randomHex(16)
	if err != nil {
		return "", err
	}
	exp := m.nowFn().Add(AdminSessionTTL).Unix()
	payload := fmt.Sprintf("a.%s.%d", nonce, exp)
	sig := signPayload(m.adminKey, payload)
	return payload + "." + sig, nil
}

// VerifyAdminSession validates the signed admin cookie.
func (m *SessionManager) VerifyAdminSession(cookieValue string) error {
	if m.adminPassword == "" {
		return ErrInvalidSession
	}
	parts := strings.Split(cookieValue, ".")
	if len(parts) != 4 || parts[0] != "a" {
		return ErrInvalidSession
	}
	nonce, expStr, sig := parts[1], parts[2], parts[3]
	if len(nonce) < 16 {
		return ErrInvalidSession
	}
	payload := parts[0] + "." + nonce + "." + expStr
	expectedSig := signPayload(m.adminKey, payload)
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return ErrInvalidSession
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || m.nowFn().Unix() > expUnix {
		return ErrInvalidSession
	}
	return nil
}

// GenerateReceiptToken issues a time-limited HMAC-SHA256 token bound strictly to paymentID.
func (m *SessionManager) GenerateReceiptToken(paymentID string) string {
	exp := m.nowFn().Add(ReceiptTokenTTL).Unix()
	payload := fmt.Sprintf("r.%s.%d", paymentID, exp)
	sig := signPayload(m.receiptKey, payload)
	return payload + "." + sig
}

// VerifyReceiptToken validates a signed receipt download token against expectedPaymentID.
func (m *SessionManager) VerifyReceiptToken(token string, expectedPaymentID string) error {
	parts := strings.Split(token, ".")
	if len(parts) != 4 || parts[0] != "r" {
		return ErrInvalidSession
	}
	paymentID, expStr, sig := parts[1], parts[2], parts[3]
	if paymentID == "" || paymentID != expectedPaymentID {
		return ErrInvalidSession
	}
	payload := parts[0] + "." + paymentID + "." + expStr
	expectedSig := signPayload(m.receiptKey, payload)
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return ErrInvalidSession
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || m.nowFn().Unix() > expUnix {
		return ErrInvalidSession
	}
	return nil
}

// HashSessionID derives the hex-encoded SHA-256 digest stored in owner_session_hash.
func HashSessionID(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:])
}

func signPayload(key []byte, payload string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
