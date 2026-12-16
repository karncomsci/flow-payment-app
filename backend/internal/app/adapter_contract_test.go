package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flow-payment-app/backend/internal/config"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/gateway"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/stripe/stripe-go/v81"
)

type memRepo struct {
	mu       sync.Mutex
	skus     map[string]*domain.CatalogSKU
	orders   map[string]*domain.Order
	payments map[string]*domain.Payment
	idem     map[string]*domain.IdempotencyRecord
	events   map[string]domain.WebhookEvent
	seq      int
}

func newMemRepo() *memRepo {
	sku := &domain.CatalogSKU{
		ID:          domain.DefaultSKUID,
		Name:        "Pro Checkout Starter Kit",
		Category:    "Digital Tools",
		Description: "Sample THB item",
		AmountMinor: 19900,
		Currency:    "thb",
		IsActive:    true,
	}
	return &memRepo{
		skus:     map[string]*domain.CatalogSKU{sku.ID: sku},
		orders:   make(map[string]*domain.Order),
		payments: make(map[string]*domain.Payment),
		idem:     make(map[string]*domain.IdempotencyRecord),
		events:   make(map[string]domain.WebhookEvent),
	}
}

func (m *memRepo) Ping(context.Context) error { return nil }
func (m *memRepo) ListCatalogSKUs(context.Context, domain.CatalogFilter) (*domain.CatalogListResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]domain.CatalogSKU, 0, len(m.skus))
	for _, s := range m.skus {
		items = append(items, *s)
	}
	return &domain.CatalogListResult{Items: items, Total: len(items), Categories: []string{"Digital Tools"}}, nil
}
func (m *memRepo) GetCatalogSKU(_ context.Context, skuID string) (*domain.CatalogSKU, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.skus[skuID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *s
	return &cp, nil
}
func (m *memRepo) GetLatestOrderForSession(_ context.Context, owner string) (*domain.Order, *domain.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest *domain.Order
	for _, o := range m.orders {
		if o.OwnerSessionHash == owner && (latest == nil || o.CreatedAt.After(latest.CreatedAt)) {
			latest = o
		}
	}
	if latest == nil {
		return nil, nil, domain.ErrNotFound
	}
	var active *domain.Payment
	for _, p := range m.payments {
		if p.OrderID == latest.ID && p.Status != domain.PaymentStatusCanceled && p.Status != domain.PaymentStatusFailed {
			cp := *p
			active = &cp
		}
	}
	cpO := *latest
	return &cpO, active, nil
}
func (m *memRepo) CreateOrder(_ context.Context, owner string, items []domain.OrderItem) (*domain.Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	now := time.Now()
	var total int64
	for _, it := range items {
		total += it.LineAmountMinor
	}
	o := &domain.Order{
		ID:               fmt.Sprintf("00000000-0000-4000-8000-%012d", m.seq),
		OwnerSessionHash: owner,
		SKUID:            items[0].SKUID,
		ItemName:         domain.OrderSummaryName(items, items[0].Name),
		Items:            append([]domain.OrderItem(nil), items...),
		AmountMinor:      total,
		Currency:         items[0].Currency,
		Status:           domain.OrderStatusUnpaid,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if sku, ok := m.skus[items[0].SKUID]; ok {
		o.Description = sku.Description
	}
	m.orders[o.ID] = o
	cp := *o
	return &cp, nil
}
func (m *memRepo) UpdateOrderItemsIfUnpaidNoActivePayment(_ context.Context, orderID, owner string, items []domain.OrderItem) (*domain.Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[orderID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if o.OwnerSessionHash != owner {
		return nil, domain.ErrForbidden
	}
	if o.Status == domain.OrderStatusPaid {
		return nil, domain.ErrOrderAlreadyPaid
	}
	var total int64
	for _, it := range items {
		total += it.LineAmountMinor
	}
	o.SKUID = items[0].SKUID
	o.ItemName = domain.OrderSummaryName(items, items[0].Name)
	o.Items = append([]domain.OrderItem(nil), items...)
	o.AmountMinor = total
	o.Currency = items[0].Currency
	o.UpdatedAt = time.Now()
	cp := *o
	return &cp, nil
}
func (m *memRepo) GetOrderByID(_ context.Context, orderID string) (*domain.Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[orderID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *o
	return &cp, nil
}
func (m *memRepo) ReservePayment(_ context.Context, in domain.ReservePaymentInput, _ time.Duration) (*domain.ReservePaymentResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[in.OrderID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if o.OwnerSessionHash != in.OwnerSessionHash {
		return nil, domain.ErrForbidden
	}
	if o.Status == domain.OrderStatusPaid {
		return nil, domain.ErrOrderAlreadyPaid
	}
	ik := in.OwnerSessionHash + "|" + in.IdempotencyKey
	if rec, exists := m.idem[ik]; exists {
		if rec.RequestHash != in.RequestHash {
			return nil, domain.ErrIdempotencyMismatch
		}
		if rec.PaymentID != nil {
			p := *m.payments[*rec.PaymentID]
			cpO := *o
			return &domain.ReservePaymentResult{Order: &cpO, Payment: &p, IdempotentReplay: true}, nil
		}
	}
	for _, p := range m.payments {
		if p.OrderID == o.ID && p.Status != domain.PaymentStatusCanceled && p.Status != domain.PaymentStatusFailed {
			cpP := *p
			cpO := *o
			return &domain.ReservePaymentResult{Order: &cpO, Payment: &cpP, ReusedExisting: true}, nil
		}
	}
	m.seq++
	now := time.Now()
	p := &domain.Payment{
		ID:               fmt.Sprintf("11111111-1111-4000-8000-%012d", m.seq),
		OrderID:          o.ID,
		OwnerSessionHash: in.OwnerSessionHash,
		CardholderName:   in.CardholderName,
		Email:            in.Email,
		AmountMinor:      o.AmountMinor,
		Currency:         o.Currency,
		Status:           domain.PaymentStatusCreating,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.payments[p.ID] = p
	pid := p.ID
	m.idem[ik] = &domain.IdempotencyRecord{
		OwnerSessionHash: in.OwnerSessionHash,
		IdempotencyKey:   in.IdempotencyKey,
		RequestHash:      in.RequestHash,
		PaymentID:        &pid,
		Status:           domain.IdempotencyInProgress,
	}
	cpP := *p
	cpO := *o
	return &domain.ReservePaymentResult{Order: &cpO, Payment: &cpP, CreatedNew: true}, nil
}
func (m *memRepo) AttachStripeIntent(_ context.Context, paymentID, owner, idemKey, piID string, status domain.PaymentStatus) (*domain.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.payments[paymentID]
	p.StripePaymentIntentID = &piID
	p.Status = status
	if rec, ok := m.idem[owner+"|"+idemKey]; ok {
		rec.Status = domain.IdempotencyCompleted
	}
	cp := *p
	return &cp, nil
}
func (m *memRepo) MarkPaymentFailedAndReleaseIdempotency(_ context.Context, paymentID, _, _ string, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.payments[paymentID]; ok {
		p.Status = domain.PaymentStatusFailed
	}
	return nil
}
func (m *memRepo) GetPaymentByID(_ context.Context, id string) (*domain.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.payments[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *p
	return &cp, nil
}
func (m *memRepo) GetPaymentByStripeIntentID(_ context.Context, piID string) (*domain.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.payments {
		if p.StripePaymentIntentID != nil && *p.StripePaymentIntentID == piID {
			cp := *p
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (m *memRepo) ClaimReconcileCooldown(context.Context, string, time.Duration, time.Duration) (bool, error) {
	return false, nil
}
func (m *memRepo) ApplyReconciledState(_ context.Context, id string, _ domain.PaymentStatus, _ *string, _ domain.CardMetadata, _ bool) (*domain.Payment, error) {
	return m.GetPaymentByID(context.Background(), id)
}
func (m *memRepo) CommitWebhookEvent(_ context.Context, in domain.WebhookCommitInput) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.events[in.EventID]; dup {
		return false, nil
	}
	p, ok := m.payments[in.PaymentID]
	if !ok {
		return false, domain.ErrNotFound
	}
	pid := in.PaymentID
	m.events[in.EventID] = domain.WebhookEvent{EventID: in.EventID, EventType: in.EventType, PaymentID: &pid, StripeCreatedAt: in.StripeCreatedAt, ProcessedAt: time.Now()}
	p.Status = in.NewStatus
	p.FailureCode = in.FailureCode
	p.CardBrand = in.Card.Brand
	p.CardLast4 = in.Card.Last4
	p.ExpMonth = in.Card.ExpMonth
	p.ExpYear = in.Card.ExpYear
	if in.MarkOrderPaid {
		if o, ok := m.orders[p.OrderID]; ok {
			o.Status = domain.OrderStatusPaid
		}
	}
	return true, nil
}
func (m *memRepo) GetAdminOverview(context.Context, domain.AdminFilter) (*domain.AdminOverview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ov := &domain.AdminOverview{
		Summary:       domain.AdminSummary{TotalOrders: len(m.orders), Currency: "thb"},
		Orders:        make([]domain.Order, 0, len(m.orders)),
		Payments:      make([]domain.AdminPaymentDTO, 0, len(m.payments)),
		WebhookEvents: make([]domain.WebhookEvent, 0, len(m.events)),
	}
	for _, o := range m.orders {
		ov.Orders = append(ov.Orders, *o)
		if o.Status == domain.OrderStatusPaid {
			ov.Summary.PaidOrders++
			ov.Summary.TotalRevenueMinor += o.AmountMinor
		} else {
			ov.Summary.UnpaidOrders++
		}
	}
	for _, p := range m.payments {
		ov.Payments = append(ov.Payments, domain.AdminPaymentDTO{
			TransactionID:  p.ID,
			OrderID:        p.OrderID,
			Status:         p.Status,
			AmountMinor:    p.AmountMinor,
			Currency:       p.Currency,
			CardholderName: p.CardholderName,
			Email:          p.Email,
			CardBrand:      p.CardBrand,
			CardLast4:      p.CardLast4,
			FailureCode:    p.FailureCode,
			FailureMessage: domain.SafeFailureMessage(p.FailureCode),
		})
	}
	for _, ev := range m.events {
		ov.WebhookEvents = append(ov.WebhookEvents, ev)
	}
	return ov, nil
}
func (m *memRepo) ClearTestData(context.Context) (*domain.ClearTestDataResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := &domain.ClearTestDataResult{
		Orders:          int64(len(m.orders)),
		Payments:        int64(len(m.payments)),
		IdempotencyKeys: int64(len(m.idem)),
		WebhookEvents:   int64(len(m.events)),
	}
	m.orders = make(map[string]*domain.Order)
	m.payments = make(map[string]*domain.Payment)
	m.idem = make(map[string]*domain.IdempotencyRecord)
	m.events = make(map[string]domain.WebhookEvent)
	return res, nil
}

func (m *memRepo) DeleteTestOrders(context.Context, []string) (*domain.ClearTestDataResult, error) {
	return nil, domain.ErrNotFound
}

// TestVercelAdapterContract simulates Vercel Go Serverless invoking Handler(w, r) with
// RequestURI="" and RequestURI="/api/index.go" across all checkout, webhook, and admin routes.
func TestVercelAdapterContract(t *testing.T) {
	const webhookSecret = "whsec_contract_test_secret_12345"
	cfg := &config.Config{
		AppEnv:                "test",
		PaymentGatewayMode:    "mock",
		StripeWebhookSecret:   webhookSecret,
		CheckoutSessionSecret: "0123456789abcdef0123456789abcdef",
		AdminPassword:         "super-secret-admin-pass",
		AllowedOrigins:        []string{"http://localhost:3000"},
		RateLimitMaxPerMin:    200,
	}
	repo := newMemRepo()
	fiberApp, err := NewFiberApp(Dependencies{
		Config:  cfg,
		Repo:    repo,
		Gateway: gateway.NewMockGateway(),
	})
	if err != nil {
		t.Fatalf("NewFiberApp: %v", err)
	}
	adapted := adaptor.FiberApp(fiberApp)

	invokeVercel := func(req *http.Request, requestURI string) *httptest.ResponseRecorder {
		req.RequestURI = requestURI
		// Mirrors api/index.go normalization:
		req.RequestURI = req.URL.String()
		rec := httptest.NewRecorder()
		adapted.ServeHTTP(rec, req)
		return rec
	}

	// 1. /health with RequestURI="" and "/api/index.go"
	for _, uri := range []string{"", "/api/index.go"} {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := invokeVercel(req, uri)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /health (uri=%q) status=%d body=%s", uri, rec.Code, rec.Body.String())
		}
	}

	// 2. GET /api/v1/catalog/skus
	catRec := invokeVercel(httptest.NewRequest(http.MethodGet, "/api/v1/catalog/skus", nil), "")
	if catRec.Code != http.StatusOK || !strings.Contains(catRec.Body.String(), domain.DefaultSKUID) {
		t.Fatalf("GET /catalog/skus failed: %d %s", catRec.Code, catRec.Body.String())
	}

	// 3. POST /api/v1/checkout/session -> issues guest cookie
	sessReq := httptest.NewRequest(http.MethodPost, "/api/v1/checkout/session", bytes.NewBufferString(`{}`))
	sessReq.Header.Set("Content-Type", "application/json")
	sessReq.Header.Set("Origin", "http://localhost:3000")
	sessRec := invokeVercel(sessReq, "/api/index.go")
	if sessRec.Code != http.StatusCreated {
		t.Fatalf("POST /checkout/session failed: %d %s", sessRec.Code, sessRec.Body.String())
	}
	cookies := sessRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected Set-Cookie for guest session")
	}
	guestCookie := cookies[0]
	var sessBody map[string]any
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessBody)
	orderID := sessBody["orderId"].(string)

	// 4. Reject unknown JSON field (client attempting to inject amount)
	badIntentReq := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"`+orderID+`","cardholderName":"Somchai","email":"a@b.com","amount":1}`))
	badIntentReq.Header.Set("Content-Type", "application/json")
	badIntentReq.Header.Set("Idempotency-Key", "idem_bad_0001")
	badIntentReq.AddCookie(guestCookie)
	badIntentRec := invokeVercel(badIntentReq, "")
	if badIntentRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown JSON field amount, got %d", badIntentRec.Code)
	}

	// 5. Valid POST /api/v1/payments/intents
	intentReq := httptest.NewRequest(http.MethodPost, "/api/v1/payments/intents", bytes.NewBufferString(`{"orderId":"`+orderID+`","cardholderName":"สมชาย ใจดี","email":"somchai@example.com"}`))
	intentReq.Header.Set("Content-Type", "application/json")
	intentReq.Header.Set("Idempotency-Key", "idem_valid_0001")
	intentReq.AddCookie(guestCookie)
	intentRec := invokeVercel(intentReq, "")
	if intentRec.Code != http.StatusCreated {
		t.Fatalf("POST /payments/intents failed: %d %s", intentRec.Code, intentRec.Body.String())
	}
	var intentBody map[string]any
	_ = json.Unmarshal(intentRec.Body.Bytes(), &intentBody)
	txID := intentBody["transactionId"].(string)

	// 6. Cross-session isolation: Session B gets 403 on Session A's payment
	sessBRec := invokeVercel(httptest.NewRequest(http.MethodPost, "/api/v1/checkout/session", nil), "")
	guestBCookie := sessBRec.Result().Cookies()[0]
	getBReq := httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+txID, nil)
	getBReq.AddCookie(guestBCookie)
	getBRec := invokeVercel(getBReq, "")
	if getBRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-session GET /payments/:id, got %d", getBRec.Code)
	}

	// 7. Signed webhook with raw whitespace preserved
	rawWebhook := []byte(fmt.Sprintf(
		"{\n  \"id\": \"evt_contract_1\",\n  \"object\": \"event\",\n  \"api_version\": \"%s\",\n  \"created\": %d,\n  \"livemode\": false,\n  \"type\": \"payment_intent.succeeded\",\n  \"data\": {\n    \"object\": {\n      \"id\": \"pi_mock_000001\",\n      \"object\": \"payment_intent\",\n      \"amount\": 19900,\n      \"amount_received\": 19900,\n      \"currency\": \"thb\",\n      \"livemode\": false,\n      \"latest_charge\": \"ch_mock_000001\",\n      \"metadata\": { \"payment_id\": \"%s\", \"app_env\": \"test\" }\n    }\n  }\n}",
		stripe.APIVersion, time.Now().Unix(), txID,
	))
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	mac.Write(rawWebhook)
	sig := fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))

	whReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/stripe", bytes.NewReader(rawWebhook))
	whReq.Header.Set("Content-Type", "application/json")
	whReq.Header.Set("Stripe-Signature", sig)
	whRec := invokeVercel(whReq, "/api/index.go")
	if whRec.Code != http.StatusOK {
		t.Fatalf("POST /webhooks/stripe failed: %d %s", whRec.Code, whRec.Body.String())
	}

	// 8. Owner GET /api/v1/payments/:id returns succeeded receipt without clientSecret or card expiry
	getAReq := httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+txID, nil)
	getAReq.AddCookie(guestCookie)
	getARec := invokeVercel(getAReq, "")
	if getARec.Code != http.StatusOK {
		t.Fatalf("GET /payments/:id failed: %d %s", getARec.Code, getARec.Body.String())
	}
	bodyStr := getARec.Body.String()
	if strings.Contains(bodyStr, "clientSecret") || strings.Contains(bodyStr, "expMonth") || strings.Contains(bodyStr, "expYear") {
		t.Fatalf("receipt DTO leaked forbidden fields: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, `"status":"succeeded"`) || !strings.Contains(bodyStr, `"cardLast4":"4242"`) {
		t.Fatalf("unexpected receipt body: %s", bodyStr)
	}

	// 8b. Receipt email generates signed download link; signed PDF & JSON work cross-session without cookie, tampered token gets 403
	emailReq := httptest.NewRequest(http.MethodPost, "/api/v1/payments/"+txID+"/receipt/email", nil)
	emailReq.Header.Set("Origin", "http://localhost:3000")
	emailReq.AddCookie(guestCookie)
	emailRec := invokeVercel(emailReq, "")
	if emailRec.Code != http.StatusOK {
		t.Fatalf("POST /receipt/email failed: %d %s", emailRec.Code, emailRec.Body.String())
	}
	var emailBody map[string]any
	_ = json.Unmarshal(emailRec.Body.Bytes(), &emailBody)
	pdfURLStr, _ := emailBody["pdfUrl"].(string)
	if !strings.Contains(pdfURLStr, "/api/v1/payments/"+txID+"/receipt.pdf?token=") {
		t.Fatalf("unexpected pdfUrl: %s", pdfURLStr)
	}
	pdfPath := strings.TrimPrefix(pdfURLStr, "http://localhost:3000")

	// Cross-session download WITH valid signed token (no cookie) -> 200 application/pdf
	pdfReq := httptest.NewRequest(http.MethodGet, pdfPath, nil)
	pdfRec := invokeVercel(pdfReq, "")
	if pdfRec.Code != http.StatusOK || !strings.HasPrefix(pdfRec.Body.String(), "%PDF-1.4") {
		t.Fatalf("GET /receipt.pdf with valid token failed: %d ct=%s", pdfRec.Code, pdfRec.Header().Get("Content-Type"))
	}
	if strings.Contains(pdfRec.Body.String(), "expMonth") || strings.Contains(pdfRec.Body.String(), "_secret_") {
		t.Fatal("PDF receipt leaked forbidden field")
	}

	// Tampered token without cookie -> 403
	badPdfReq := httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+txID+"/receipt.pdf?token=r."+txID+".9999999999.tampered", nil)
	badPdfRec := invokeVercel(badPdfReq, "")
	if badPdfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tampered receipt token, got %d", badPdfRec.Code)
	}

	// 9. Admin endpoints: unauthenticated 401 -> login -> overview -> clear-test-data
	unauthAdmin := invokeVercel(httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil), "")
	if unauthAdmin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated admin overview, got %d", unauthAdmin.Code)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", bytes.NewBufferString(`{"password":"super-secret-admin-pass"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := invokeVercel(loginReq, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	adminCookie := loginRec.Result().Cookies()[0]

	ovReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
	ovReq.AddCookie(adminCookie)
	ovRec := invokeVercel(ovReq, "")
	if ovRec.Code != http.StatusOK || strings.Contains(ovRec.Body.String(), "expMonth") || strings.Contains(ovRec.Body.String(), "clientSecret") {
		t.Fatalf("admin overview failed or leaked forbidden fields: %d %s", ovRec.Code, ovRec.Body.String())
	}

	clearReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/clear-test-data", bytes.NewBufferString(`{"confirm":"CLEAR_TEST_DATA"}`))
	clearReq.Header.Set("Content-Type", "application/json")
	clearReq.AddCookie(adminCookie)
	clearRec := invokeVercel(clearReq, "")
	if clearRec.Code != http.StatusOK {
		t.Fatalf("admin clear-test-data failed: %d %s", clearRec.Code, clearRec.Body.String())
	}
}
