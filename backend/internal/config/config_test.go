package config

import (
	"testing"
)

func TestLoad_FailClosedGuards(t *testing.T) {
	baseEnv := func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("VERCEL", "")
		t.Setenv("DATABASE_URL", "postgres://postgres:postgres@127.0.0.1:5432/flow_payment?sslmode=disable")
		t.Setenv("PAYMENT_GATEWAY_MODE", "mock")
		t.Setenv("CHECKOUT_SESSION_SECRET", "0123456789abcdef0123456789abcdef")
		t.Setenv("ADMIN_PASSWORD", "test-admin")
	}

	t.Run("mock allowed in local development", func(t *testing.T) {
		baseEnv(t)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected valid local mock config, got %v", err)
		}
		if !cfg.CanClearTestData() {
			t.Fatal("expected CanClearTestData=true in local development")
		}
	})

	t.Run("mock blocked when VERCEL=1", func(t *testing.T) {
		baseEnv(t)
		t.Setenv("VERCEL", "1")
		t.Setenv("DATABASE_URL", "postgres://user:pass@host/db?sslmode=require")
		if _, err := Load(); err == nil {
			t.Fatal("expected mock mode to fail closed when VERCEL=1")
		}
	})

	t.Run("mock blocked when APP_ENV=production", func(t *testing.T) {
		baseEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://user:pass@host/db?sslmode=require")
		if _, err := Load(); err == nil {
			t.Fatal("expected mock mode to fail closed when APP_ENV=production")
		}
	})

	t.Run("TLS required on VERCEL=1", func(t *testing.T) {
		baseEnv(t)
		t.Setenv("VERCEL", "1")
		t.Setenv("PAYMENT_GATEWAY_MODE", "stripe")
		t.Setenv("STRIPE_SECRET_KEY", "sk_test_123")
		t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_123")
		t.Setenv("DATABASE_URL", "postgres://user:pass@host/db?sslmode=disable")
		if _, err := Load(); err == nil {
			t.Fatal("expected sslmode=disable to fail on VERCEL=1")
		}
	})

	t.Run("CanClearTestData false on production or sk_live_", func(t *testing.T) {
		if (&Config{AppEnv: "production", StripeSecretKey: "sk_test_123"}).CanClearTestData() {
			t.Fatal("expected CanClearTestData=false in production")
		}
		if (&Config{AppEnv: "development", StripeSecretKey: "sk_live_123"}).CanClearTestData() {
			t.Fatal("expected CanClearTestData=false with sk_live_")
		}
		if (&Config{AppEnv: "development", StripeSecretKey: "rk_live_123"}).CanClearTestData() {
			t.Fatal("expected CanClearTestData=false with rk_live_")
		}
		if (&Config{AppEnv: "development", PaymentGatewayMode: "stripe", StripeSecretKey: "unknown"}).CanClearTestData() {
			t.Fatal("expected CanClearTestData=false with unrecognized Stripe credentials")
		}
		if !(&Config{AppEnv: "development", StripeSecretKey: "sk_test_123"}).CanClearTestData() {
			t.Fatal("expected CanClearTestData=true in development with sk_test_")
		}
	})
}
