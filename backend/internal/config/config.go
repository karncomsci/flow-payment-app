package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds validated runtime configuration loaded from OS env (and .env.local in non-production local runs).
type Config struct {
	AppEnv                string
	IsVercel              bool
	Port                  string
	DatabaseURL           string
	DirectDatabaseURL     string
	PaymentGatewayMode    string
	StripeSecretKey       string
	StripeWebhookSecret   string
	CheckoutSessionSecret string
	AdminPassword         string
	AllowedOrigins        []string
	RateLimitMaxPerMin    int
	AppPublicURL          string
	ResendAPIKey          string
	ReceiptFromEmail      string
	SMTPHost              string
	SMTPPort              string
	SMTPUser              string
	SMTPPass              string
}

// LoadDotEnvLocal loads key=value pairs from .env.local (in current dir or backend/) when not running on Vercel/production.
// Existing OS environment variables always take precedence.
func LoadDotEnvLocal() {
	if os.Getenv("VERCEL") == "1" || strings.EqualFold(os.Getenv("APP_ENV"), "production") {
		return
	}
	candidates := []string{".env.local", filepath.Join("backend", ".env.local")}
	for _, path := range candidates {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			idx := strings.IndexByte(line, '=')
			if idx <= 0 {
				continue
			}
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])
			val = strings.Trim(val, `"'`)
			if key != "" && os.Getenv(key) == "" {
				_ = os.Setenv(key, val)
			}
		}
		_ = f.Close()
		break
	}
}

// Load validates and returns runtime Config. Enforces fail-closed mock isolation and TLS rules.
func Load() (*Config, error) {
	LoadDotEnvLocal()

	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = "development"
	}
	if appEnv != "development" && appEnv != "test" && appEnv != "production" {
		return nil, fmt.Errorf("invalid APP_ENV %q: must be development, test, or production", appEnv)
	}

	isVercel := os.Getenv("VERCEL") == "1"

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if isVercel || appEnv == "production" {
		if err := validateTLSDatabaseURL(dbURL); err != nil {
			return nil, fmt.Errorf("DATABASE_URL TLS policy violation: %w", err)
		}
	}

	gatewayMode := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_GATEWAY_MODE")))
	if gatewayMode == "" {
		gatewayMode = "stripe"
	}
	if gatewayMode != "stripe" && gatewayMode != "mock" {
		return nil, fmt.Errorf("invalid PAYMENT_GATEWAY_MODE %q: must be stripe or mock", gatewayMode)
	}
	// Fail-closed mock isolation guard: mock mode allowed ONLY when (development|test) && !VERCEL.
	if gatewayMode == "mock" && (isVercel || (appEnv != "development" && appEnv != "test")) {
		return nil, errors.New("PAYMENT_GATEWAY_MODE=mock is strictly forbidden when VERCEL=1 or APP_ENV=production")
	}

	stripeSecretKey := strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY"))
	stripeWebhookSecret := strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET"))
	if gatewayMode == "stripe" {
		if stripeSecretKey == "" {
			return nil, errors.New("STRIPE_SECRET_KEY is required when PAYMENT_GATEWAY_MODE=stripe")
		}
		if stripeWebhookSecret == "" {
			return nil, errors.New("STRIPE_WEBHOOK_SECRET is required when PAYMENT_GATEWAY_MODE=stripe")
		}
	}

	sessionSecret := strings.TrimSpace(os.Getenv("CHECKOUT_SESSION_SECRET"))
	if len(sessionSecret) < 32 {
		return nil, errors.New("CHECKOUT_SESSION_SECRET must be at least 32 bytes")
	}

	allowedRaw := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS"))
	var allowedOrigins []string
	if allowedRaw != "" {
		for _, part := range strings.Split(allowedRaw, ",") {
			origin := strings.TrimRight(strings.TrimSpace(part), "/")
			if origin != "" {
				allowedOrigins = append(allowedOrigins, origin)
			}
		}
	}

	rateLimit := 60
	if rawLimit := strings.TrimSpace(os.Getenv("RATE_LIMIT_MAX_PER_MIN")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			return nil, fmt.Errorf("invalid RATE_LIMIT_MAX_PER_MIN %q", rawLimit)
		}
		rateLimit = parsed
	}

	return &Config{
		AppEnv:                appEnv,
		IsVercel:              isVercel,
		Port:                  port,
		DatabaseURL:           dbURL,
		DirectDatabaseURL:     strings.TrimSpace(os.Getenv("DIRECT_DATABASE_URL")),
		PaymentGatewayMode:    gatewayMode,
		StripeSecretKey:       stripeSecretKey,
		StripeWebhookSecret:   stripeWebhookSecret,
		CheckoutSessionSecret: sessionSecret,
		AdminPassword:         strings.TrimSpace(os.Getenv("ADMIN_PASSWORD")),
		AllowedOrigins:        allowedOrigins,
		RateLimitMaxPerMin:    rateLimit,
		AppPublicURL:          strings.TrimRight(strings.TrimSpace(os.Getenv("APP_PUBLIC_URL")), "/"),
		ResendAPIKey:          strings.TrimSpace(os.Getenv("RESEND_API_KEY")),
		ReceiptFromEmail:      strings.TrimSpace(os.Getenv("RECEIPT_FROM_EMAIL")),
		SMTPHost:              strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:              strings.TrimSpace(os.Getenv("SMTP_PORT")),
		SMTPUser:              strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPass:              strings.TrimSpace(os.Getenv("SMTP_PASS")),
	}, nil
}

// CanClearTestData permits destructive admin actions only in non-production
// with the mock gateway or recognized Stripe test credentials.
func (c *Config) CanClearTestData() bool {
	if c == nil {
		return false
	}
	if strings.EqualFold(c.AppEnv, "production") {
		return false
	}
	if strings.HasPrefix(c.StripeSecretKey, "sk_live_") || strings.HasPrefix(c.StripeSecretKey, "rk_live_") {
		return false
	}
	return c.PaymentGatewayMode == "mock" ||
		strings.HasPrefix(c.StripeSecretKey, "sk_test_") ||
		strings.HasPrefix(c.StripeSecretKey, "rk_test_")
}

// IsSecureCookie returns true when cookies must set the Secure flag.
func (c *Config) IsSecureCookie() bool {
	return c != nil && (c.IsVercel || c.AppEnv == "production")
}

func validateTLSDatabaseURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL format: %w", err)
	}
	sslmode := strings.ToLower(strings.TrimSpace(parsed.Query().Get("sslmode")))
	switch sslmode {
	case "require", "verify-ca", "verify-full":
		return nil
	default:
		return fmt.Errorf("sslmode must be require, verify-ca, or verify-full on Vercel/production (got %q)", sslmode)
	}
}
