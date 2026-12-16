package handler_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flow-payment-app/backend/internal/app"
	"github.com/flow-payment-app/backend/internal/config"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/gateway"
)

type stubRepo struct {
	pingErr    error
	catalogErr error
	skuErr     error
	reserveErr error
	payErr     error
	adminErr   error
	order      *domain.Order
}

func (s *stubRepo) Ping(context.Context) error { return s.pingErr }
func (s *stubRepo) ListCatalogSKUs(context.Context, domain.CatalogFilter) (*domain.CatalogListResult, error) {
	if s.catalogErr != nil {
		return nil, s.catalogErr
	}
	return &domain.CatalogListResult{Items: []domain.CatalogSKU{}, Total: 0, Categories: []string{}}, nil
}
func (s *stubRepo) GetCatalogSKU(context.Context, string) (*domain.CatalogSKU, error) {
	if s.skuErr != nil {
		return nil, s.skuErr
	}
	return &domain.CatalogSKU{ID: domain.DefaultSKUID, Name: "Kit", AmountMinor: 19900, Currency: "thb"}, nil
}
func (s *stubRepo) GetLatestOrderForSession(context.Context, string) (*domain.Order, *domain.Payment, error) {
	if s.order == nil {
		return nil, nil, domain.ErrNotFound
	}
	return s.order, nil, nil
}
func (s *stubRepo) CreateOrder(_ context.Context, _ string, items []domain.OrderItem) (*domain.Order, error) {
	return &domain.Order{ID: "ord-1", SKUID: domain.DefaultSKUID, ItemName: "Kit", Items: items, AmountMinor: 19900, Currency: "thb", Status: domain.OrderStatusUnpaid}, nil
}
func (s *stubRepo) UpdateOrderItemsIfUnpaidNoActivePayment(context.Context, string, string, []domain.OrderItem) (*domain.Order, error) {
	return nil, domain.ErrOrderHasActivePayment
}
func (s *stubRepo) GetOrderByID(context.Context, string) (*domain.Order, error) {
	return nil, domain.ErrNotFound
}
func (s *stubRepo) ReservePayment(context.Context, domain.ReservePaymentInput, time.Duration) (*domain.ReservePaymentResult, error) {
	return nil, s.reserveErr
}
func (s *stubRepo) AttachStripeIntent(context.Context, string, string, string, string, domain.PaymentStatus) (*domain.Payment, error) {
	return nil, nil
}
func (s *stubRepo) MarkPaymentFailedAndReleaseIdempotency(context.Context, string, string, string, string) error {
	return nil
}
func (s *stubRepo) GetPaymentByID(context.Context, string) (*domain.Payment, error) {
	return nil, s.payErr
}
func (s *stubRepo) GetPaymentByStripeIntentID(context.Context, string) (*domain.Payment, error) {
	return nil, domain.ErrNotFound
}
func (s *stubRepo) ClaimReconcileCooldown(context.Context, string, time.Duration, time.Duration) (bool, error) {
	return false, nil
}
func (s *stubRepo) ApplyReconciledState(context.Context, string, domain.PaymentStatus, *string, domain.CardMetadata, bool) (*domain.Payment, error) {
	return nil, nil
}
func (s *stubRepo) CommitWebhookEvent(context.Context, domain.WebhookCommitInput) (bool, error) {
	return true, nil
}
func (s *stubRepo) GetAdminOverview(context.Context, domain.AdminFilter) (*domain.AdminOverview, error) {
	if s.adminErr != nil {
		return nil, s.adminErr
	}
	return &domain.AdminOverview{Summary: domain.AdminSummary{Currency: "thb"}}, nil
}
func (s *stubRepo) ClearTestData(context.Context) (*domain.ClearTestDataResult, error) {
	return &domain.ClearTestDataResult{}, nil
}

func (s *stubRepo) DeleteTestOrders(context.Context, []string) (*domain.ClearTestDataResult, error) {
	return &domain.ClearTestDataResult{Orders: 1}, nil
}

func TestHandlers_ErrorAndSecurityPaths(t *testing.T) {
	repo := &stubRepo{}
	cfg := &config.Config{
		AppEnv:                "test",
		PaymentGatewayMode:    "mock",
		StripeWebhookSecret:   "whsec_test_12345",
		CheckoutSessionSecret: "0123456789abcdef0123456789abcdef",
		AdminPassword:         "admin-secret-123",
		AllowedOrigins:        []string{"http://localhost:3000"},
		RateLimitMaxPerMin:    200,
	}
	fiberApp, err := app.NewFiberApp(app.Dependencies{Config: cfg, Repo: repo, Gateway: gateway.NewMockGateway()})
	if err != nil {
		t.Fatalf("NewFiberApp: %v", err)
	}

	// 1. Health 503 on DB error
	repo.pingErr = errors.New("db down")
	resp, _ := fiberApp.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 health, got %d", resp.StatusCode)
	}
	repo.pingErr = nil

	// 2. Catalog invalid query params -> 400
	for _, qs := range []string{"minPriceMinor=-1", "maxPriceMinor=abc", "limit=999", "offset=-5"} {
		resp, _ = fiberApp.Test(httptest.NewRequest(http.MethodGet, "/api/v1/catalog/skus?"+qs, nil))
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", qs, resp.StatusCode)
		}
	}

	// 3. Invalid Origin -> 403
	badOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/checkout/session", bytes.NewBufferString(`{}`))
	badOrigin.Header.Set("Content-Type", "application/json")
	badOrigin.Header.Set("Origin", "https://evil.example.com")
	resp, _ = fiberApp.Test(badOrigin)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for invalid Origin, got %d", resp.StatusCode)
	}

	// 4. Oversized JSON (>16KB) -> 413
	huge := `{"skuId":"` + strings.Repeat("a", 17000) + `"}`
	bigReq := httptest.NewRequest(http.MethodPost, "/api/v1/checkout/session", bytes.NewBufferString(huge))
	bigReq.Header.Set("Content-Type", "application/json")
	resp, _ = fiberApp.Test(bigReq)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >16KB JSON, got %d", resp.StatusCode)
	}

	// 5. Missing guest session on POST /intents and GET /payments/:id -> 401
	noSess := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"o","cardholderName":"AB","email":"a@b.com"}`))
	noSess.Header.Set("Content-Type", "application/json")
	resp, _ = fiberApp.Test(noSess)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", resp.StatusCode)
	}
	resp, _ = fiberApp.Test(httptest.NewRequest(http.MethodGet, "/api/v1/payments/p1", nil))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session on GET payment, got %d", resp.StatusCode)
	}

	// Get a valid guest session cookie
	sessResp, _ := fiberApp.Test(httptest.NewRequest(http.MethodPost, "/api/v1/checkout/session", nil))
	guestCookie := sessResp.Cookies()[0]

	// 6. Validation errors (422) and missing Idempotency-Key (400)
	valReq := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"ord-1","cardholderName":"---","email":"bad"}`))
	valReq.Header.Set("Content-Type", "application/json")
	valReq.Header.Set("Idempotency-Key", "idem_valid_12345")
	valReq.AddCookie(guestCookie)
	resp, _ = fiberApp.Test(valReq)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 validation error, got %d", resp.StatusCode)
	}

	noIdem := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"ord-1","cardholderName":"Somchai","email":"s@example.com"}`))
	noIdem.Header.Set("Content-Type", "application/json")
	noIdem.AddCookie(guestCookie)
	resp, _ = fiberApp.Test(noIdem)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 missing Idempotency-Key, got %d", resp.StatusCode)
	}

	// 7. Repository conflict/notfound/forbidden mappings on POST /intents
	for _, tc := range []struct {
		err  error
		want int
	}{
		{domain.ErrNotFound, http.StatusNotFound},
		{domain.ErrForbidden, http.StatusForbidden},
		{domain.ErrOrderAlreadyPaid, http.StatusConflict},
		{domain.ErrIdempotencyMismatch, http.StatusConflict},
		{domain.ErrPaymentInProgress, http.StatusConflict},
	} {
		repo.reserveErr = tc.err
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"ord-1","cardholderName":"Somchai","email":"s@example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "idem_valid_12345")
		req.AddCookie(guestCookie)
		resp, _ = fiberApp.Test(req)
		if resp.StatusCode != tc.want {
			t.Fatalf("reserveErr=%v: want %d got %d", tc.err, tc.want, resp.StatusCode)
		}
	}

	// 8. GET /payments/:id not found -> 404
	repo.payErr = domain.ErrNotFound
	getNF := httptest.NewRequest(http.MethodGet, "/api/v1/payments/missing", nil)
	getNF.AddCookie(guestCookie)
	resp, _ = fiberApp.Test(getNF)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 payment not found, got %d", resp.StatusCode)
	}

	// 9. Webhook invalid signature -> 400
	badWh := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/stripe", bytes.NewBufferString(`{}`))
	badWh.Header.Set("Stripe-Signature", "t=1,v1=invalid")
	resp, _ = fiberApp.Test(badWh)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid webhook sig, got %d", resp.StatusCode)
	}

	// 10. Admin wrong password (401), logout (200), production clear-test-data (403), bad confirm (400)
	badLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", bytes.NewBufferString(`{"password":"wrong"}`))
	badLogin.Header.Set("Content-Type", "application/json")
	resp, _ = fiberApp.Test(badLogin)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 wrong admin password, got %d", resp.StatusCode)
	}

	okLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", bytes.NewBufferString(`{"password":"admin-secret-123"}`))
	okLogin.Header.Set("Content-Type", "application/json")
	loginResp, _ := fiberApp.Test(okLogin)
	adminCookie := loginResp.Cookies()[0]

	badConfirm := httptest.NewRequest(http.MethodPost, "/api/v1/admin/clear-test-data", bytes.NewBufferString(`{"confirm":"NOPE"}`))
	badConfirm.Header.Set("Content-Type", "application/json")
	badConfirm.AddCookie(adminCookie)
	resp, _ = fiberApp.Test(badConfirm)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid clear confirm, got %d", resp.StatusCode)
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/logout", nil)
	logoutReq.AddCookie(adminCookie)
	resp, _ = fiberApp.Test(logoutReq)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 admin logout, got %d", resp.StatusCode)
	}

	// Production config: clear-test-data must return 403 even when authenticated
	prodCfg := *cfg
	prodCfg.AppEnv = "production"
	prodApp, _ := app.NewFiberApp(app.Dependencies{Config: &prodCfg, Repo: repo, Gateway: gateway.NewMockGateway()})
	pLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", bytes.NewBufferString(`{"password":"admin-secret-123"}`))
	pLogin.Header.Set("Content-Type", "application/json")
	pLoginResp, _ := prodApp.Test(pLogin)
	pAdminCookie := pLoginResp.Cookies()[0]

	pClear := httptest.NewRequest(http.MethodPost, "/api/v1/admin/clear-test-data", bytes.NewBufferString(`{"confirm":"CLEAR_TEST_DATA"}`))
	pClear.Header.Set("Content-Type", "application/json")
	pClear.AddCookie(pAdminCookie)
	resp, _ = prodApp.Test(pClear)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 clear-test-data in production, got %d", resp.StatusCode)
	}

	pDelete := httptest.NewRequest(http.MethodPost, "/api/v1/admin/delete-test-orders", bytes.NewBufferString(`{"confirm":"DELETE_TEST_ORDERS","orderIds":["00000000-0000-4000-8000-000000000001"]}`))
	pDelete.Header.Set("Content-Type", "application/json")
	pDelete.AddCookie(pAdminCookie)
	resp, _ = prodApp.Test(pDelete)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 delete-test-orders in production, got %d", resp.StatusCode)
	}
}
