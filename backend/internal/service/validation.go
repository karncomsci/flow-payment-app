package service

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// ValidationErrors maps field names to user-facing validation messages.
type ValidationErrors map[string]string

func (v ValidationErrors) Error() string {
	return "validation failed"
}

// ValidateCardholderName enforces shared Unicode/Thai rules aligned with frontend Zod validation:
// NFC-normalized, trimmed, 2-100 Unicode code points, only \p{L}, \p{M}, ASCII space, '-', '.', and >= 1 \p{L}.
func ValidateCardholderName(raw string) (string, string) {
	normalized := strings.TrimSpace(norm.NFC.String(raw))
	runeCount := utf8.RuneCountInString(normalized)
	if runeCount < 2 || runeCount > 100 {
		return "", "Cardholder name must be between 2 and 100 characters."
	}

	hasLetter := false
	for _, r := range normalized {
		if unicode.IsLetter(r) {
			hasLetter = true
			continue
		}
		if unicode.Is(unicode.M, r) {
			continue
		}
		if r == ' ' || r == '-' || r == '.' {
			continue
		}
		return "", "Cardholder name contains unsupported characters."
	}
	if !hasLetter {
		return "", "Cardholder name must include at least one letter."
	}
	return normalized, ""
}

// ValidateEmail trims, lowercases, and validates email format (<= 254 chars, valid domain with dot).
func ValidateEmail(raw string) (string, string) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 254 {
		return "", "Please enter a valid email address."
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return "", "Please enter a valid email address."
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", "Please enter a valid email address."
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "Please enter a valid email address."
	}
	domainPart := parts[1]
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") || strings.Contains(domainPart, "..") {
		return "", "Please enter a valid email address."
	}
	labels := strings.Split(domainPart, ".")
	if len(labels[len(labels)-1]) < 2 {
		return "", "Please enter a valid email address."
	}
	return email, ""
}

// ValidateIdempotencyKey enforces 8-128 visible ASCII characters.
func ValidateIdempotencyKey(raw string) (string, string) {
	key := strings.TrimSpace(raw)
	if len(key) < 8 || len(key) > 128 {
		return "", "Idempotency-Key header must be between 8 and 128 characters."
	}
	for _, r := range key {
		if r < 33 || r > 126 {
			return "", "Idempotency-Key header contains invalid characters."
		}
	}
	return key, ""
}
