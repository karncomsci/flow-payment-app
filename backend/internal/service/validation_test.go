package service

import (
	"strings"
	"testing"

	"github.com/flow-payment-app/backend/internal/domain"
)

func TestValidateCardholderName(t *testing.T) {
	validCases := []string{
		"Somchai Jaidee",
		"สมชาย ใจดี",
		"กิตติ์ พัฒน์-สกุล.",
		"Élodie O-Neil",
		"AB",
		strings.Repeat("ก", 100),
	}
	for _, tc := range validCases {
		got, errMsg := ValidateCardholderName(tc)
		if errMsg != "" {
			t.Errorf("expected %q to be valid, got error: %s", tc, errMsg)
		}
		if got == "" {
			t.Errorf("expected normalized name for %q", tc)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"A",
		"---",
		"...",
		"  - . ",
		"\u0E31\u0E48", // Thai combining marks only without any base letter
		"John123",
		"<script>alert(1)</script>",
		strings.Repeat("a", 101),
	}
	for _, tc := range invalidCases {
		_, errMsg := ValidateCardholderName(tc)
		if errMsg == "" {
			t.Errorf("expected %q to be invalid, but validation passed", tc)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	valid := []string{
		"somchai@example.com",
		"  UPPER@Example.co.th ",
		"user+tag@sub.domain.org",
	}
	for _, tc := range valid {
		got, errMsg := ValidateEmail(tc)
		if errMsg != "" {
			t.Errorf("expected %q valid, got error: %s", tc, errMsg)
		}
		if got != strings.ToLower(strings.TrimSpace(tc)) {
			t.Errorf("expected lowercased trimmed email, got %q", got)
		}
	}

	invalid := []string{
		"",
		"not-an-email",
		"user@localhost",
		"user@.example.com",
		"user@example..com",
		"user@example.c",
		"user name@example.com",
		strings.Repeat("a", 245) + "@example.com",
	}
	for _, tc := range invalid {
		_, errMsg := ValidateEmail(tc)
		if errMsg == "" {
			t.Errorf("expected %q invalid, but passed", tc)
		}
	}
}

func TestValidateIdempotencyKey(t *testing.T) {
	if _, msg := ValidateIdempotencyKey("idem_12345678"); msg != "" {
		t.Fatalf("unexpected error: %s", msg)
	}
	if _, msg := ValidateIdempotencyKey("short"); msg == "" {
		t.Fatal("expected short key to fail")
	}
	if _, msg := ValidateIdempotencyKey(strings.Repeat("k", 129)); msg == "" {
		t.Fatal("expected overly long key to fail")
	}
	if _, msg := ValidateIdempotencyKey("has space key"); msg == "" {
		t.Fatal("expected key with space to fail")
	}
}

func TestSafeFailureMessageAllowlist(t *testing.T) {
	cases := map[string]string{
		"card_declined":           "declined",
		"insufficient_funds":      "insufficient funds",
		"expired_card":            "expired",
		"incorrect_cvc":           "CVV",
		"authentication_required": "authentication",
		"3ds_canceled":            "authentication",
		"unknown_internal_error":  "could not be completed",
	}
	for code, wantSubstr := range cases {
		c := code
		msg := domain.SafeFailureMessage(&c)
		if msg == nil || !strings.Contains(*msg, wantSubstr) {
			t.Errorf("SafeFailureMessage(%q) = %v, want substring %q", code, msg, wantSubstr)
		}
	}
	if domain.SafeFailureMessage(nil) != nil {
		t.Error("expected nil failure message for nil code")
	}
}
