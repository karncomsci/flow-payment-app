package app

import (
	"fmt"

	"github.com/flow-payment-app/backend/internal/auth"
	"github.com/flow-payment-app/backend/internal/config"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/gateway"
	"github.com/flow-payment-app/backend/internal/handler"
	"github.com/flow-payment-app/backend/internal/mailer"
	"github.com/flow-payment-app/backend/internal/middleware"
	"github.com/flow-payment-app/backend/internal/service"
	"github.com/gofiber/fiber/v2"
)

const GlobalBodyLimitBytes = 256 * 1024

// Dependencies allows injecting mocks in unit/contract tests or real adapters in runtime.
type Dependencies struct {
	Config  *config.Config
	Repo    domain.Repository
	Gateway domain.PaymentGateway
}

// NewFiberApp constructs the shared Fiber v2 application used by both localserver and Vercel api/index.go.
func NewFiberApp(deps Dependencies) (*fiber.App, error) {
	if deps.Config == nil {
		return nil, fmt.Errorf("config is required")
	}
	if deps.Repo == nil {
		return nil, fmt.Errorf("repository is required")
	}

	gw := deps.Gateway
	if gw == nil {
		if deps.Config.PaymentGatewayMode == "mock" {
			gw = gateway.NewMockGateway()
		} else {
			gw = gateway.NewStripeGateway(deps.Config.StripeSecretKey)
		}
	}

	sessionMgr, err := auth.NewSessionManager(deps.Config.CheckoutSessionSecret, deps.Config.AdminPassword)
	if err != nil {
		return nil, fmt.Errorf("init session manager: %w", err)
	}

	checkoutSvc := service.NewCheckoutService(deps.Repo)
	paymentSvc := service.NewPaymentService(deps.Repo, gw, deps.Config.AppEnv)
	webhookSvc := service.NewWebhookService(deps.Repo, gw, deps.Config.StripeWebhookSecret, deps.Config.AppEnv)
	adminSvc := service.NewAdminService(deps.Repo, deps.Config.CanClearTestData())

	mailSender := mailer.NewSender(deps.Config)
	h := handler.NewHandler(deps.Repo, checkoutSvc, paymentSvc, webhookSvc, sessionMgr, mailSender, deps.Config.AppPublicURL, deps.Config.IsSecureCookie())
	adminH := handler.NewAdminHandler(adminSvc, sessionMgr, deps.Config.IsSecureCookie())

	app := fiber.New(fiber.Config{
		BodyLimit:               GlobalBodyLimitBytes,
		ProxyHeader:             "X-Vercel-Forwarded-For",
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"},
		DisableStartupMessage:   true,
	})

	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.RedactingLogger())

	// Health endpoint (no rate limit, no cache)
	app.Get("/health", middleware.NoStore(), h.Health)

	// Stripe webhook endpoint (raw body, NO tight IP rate limit, NO Origin check, global 256KB body limit)
	app.Post("/api/v1/webhooks/stripe", h.HandleStripeWebhook)

	// Browser client API routes (Same-Origin proxy + Origin check + rate limit + 16KB body limit)
	clientRateLimit := middleware.RateLimiter(deps.Config.RateLimitMaxPerMin)
	adminLoginRateLimit := middleware.RateLimiter(15)
	originCheck := middleware.OriginCheck(deps.Config.AllowedOrigins)

	v1 := app.Group("/api/v1")

	v1.Get("/catalog/skus", clientRateLimit, h.ListCatalogSKUs)

	v1.Post("/checkout/session",
		middleware.NoStore(),
		clientRateLimit,
		originCheck,
		middleware.RequireJSONAndBodyLimit(middleware.MaxClientJSONBodyBytes, false),
		h.BootstrapCheckoutSession,
	)

	v1.Post("/payments/intents",
		middleware.NoStore(),
		clientRateLimit,
		originCheck,
		middleware.RequireJSONAndBodyLimit(middleware.MaxClientJSONBodyBytes, true),
		h.CreatePaymentIntent,
	)

	v1.Get("/payments/:id",
		middleware.NoStore(),
		clientRateLimit,
		h.GetPaymentStatus,
	)

	v1.Get("/payments/:id/receipt",
		middleware.NoStore(),
		clientRateLimit,
		h.GetPaymentReceiptJSON,
	)

	v1.Get("/payments/:id/receipt.pdf",
		middleware.NoStore(),
		clientRateLimit,
		h.DownloadPaymentReceiptPDF,
	)

	v1.Post("/payments/:id/receipt/email",
		middleware.NoStore(),
		clientRateLimit,
		originCheck,
		h.SendReceiptEmail,
	)

	// Admin endpoints
	admin := v1.Group("/admin", middleware.NoStore())
	admin.Post("/login",
		adminLoginRateLimit,
		originCheck,
		middleware.RequireJSONAndBodyLimit(middleware.MaxClientJSONBodyBytes, true),
		adminH.Login,
	)
	admin.Post("/logout",
		clientRateLimit,
		originCheck,
		adminH.Logout,
	)
	admin.Get("/overview",
		clientRateLimit,
		adminH.GetOverview,
	)
	admin.Post("/clear-test-data",
		clientRateLimit,
		originCheck,
		middleware.RequireJSONAndBodyLimit(middleware.MaxClientJSONBodyBytes, true),
		adminH.ClearTestData,
	)
	admin.Post("/delete-test-orders",
		clientRateLimit,
		originCheck,
		middleware.RequireJSONAndBodyLimit(middleware.MaxClientJSONBodyBytes, true),
		adminH.DeleteTestOrders,
	)

	return app, nil
}
