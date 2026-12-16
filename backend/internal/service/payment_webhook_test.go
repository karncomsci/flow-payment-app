package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/gateway"
	"github.com/stripe/stripe-go/v81"
)

type fakeRepo struct {
	order            *domain.Order
	payment          *domain.Payment
	reserveResult    *domain.ReservePaymentResult
	reserveErr       error
	attachErr        error
	markFailedCalled bool
	reconcileClaimed bool
	webhookCommitted []domain.WebhookCommitInput
	processedEvents  map[string]bool
}

func (f *fakeRepo) Ping(context.Context) error { return nil }
func (f *fakeRepo) ListCatalogSKUs(context.Context, domain.CatalogFilter) (*domain.CatalogListResult, error) {
	return &domain.CatalogListResult{
		Items:      []domain.CatalogSKU{{ID: domain.DefaultSKUID, Name: "Pro Kit", Category: "Digital Tools", AmountMinor: 19900, Currency: "thb"}},
		Total:      1,
		Categories: []string{"Digital Tools"},
	}, nil
}
func (f *fakeRepo) GetCatalogSKU(_ context.Context, skuID string) (*domain.CatalogSKU, error) {
	return &domain.CatalogSKU{ID: skuID, Name: "Pro Kit", Category: "Digital Tools", Description: "desc", AmountMinor: 19900, Currency: "thb", IsActive: true}, nil
}
func (f *fakeRepo) GetLatestOrderForSession(context.Context, string) (*domain.Order, *domain.Payment, error) {
	if f.order == nil {
		return nil, nil, domain.ErrNotFound
	}
	return f.order, f.payment, nil
}
func (f *fakeRepo) CreateOrder(_ context.Context, ownerHash string, items []domain.OrderItem) (*domain.Order, error) {
	var total int64
	for _, it := range items {
		total += it.LineAmountMinor
	}
	f.order = &domain.Order{
		ID: "ord-1", OwnerSessionHash: ownerHash, SKUID: items[0].SKUID,
		ItemName:    domain.OrderSummaryName(items, items[0].Name),
		Items:       append([]domain.OrderItem(nil), items...),
		AmountMinor: total, Currency: items[0].Currency, Status: domain.OrderStatusUnpaid,
	}
	return f.order, nil
}
func (f *fakeRepo) UpdateOrderItemsIfUnpaidNoActivePayment(_ context.Context, _, _ string, items []domain.OrderItem) (*domain.Order, error) {
	var total int64
	for _, it := range items {
		total += it.LineAmountMinor
	}
	f.order.SKUID = items[0].SKUID
	f.order.ItemName = domain.OrderSummaryName(items, items[0].Name)
	f.order.Items = append([]domain.OrderItem(nil), items...)
	f.order.AmountMinor = total
	return f.order, nil
}
func (f *fakeRepo) GetOrderByID(context.Context, string) (*domain.Order, error) {
	if f.order == nil {
		return nil, domain.ErrNotFound
	}
	return f.order, nil
}
func (f *fakeRepo) ReservePayment(context.Context, domain.ReservePaymentInput, time.Duration) (*domain.ReservePaymentResult, error) {
	if f.reserveErr != nil {
		return nil, f.reserveErr
	}
	return f.reserveResult, nil
}
func (f *fakeRepo) AttachStripeIntent(_ context.Context, _, _, _, stripeIntentID string, status domain.PaymentStatus) (*domain.Payment, error) {
	if f.attachErr != nil {
		return nil, f.attachErr
	}
	f.payment.StripePaymentIntentID = &stripeIntentID
	f.payment.Status = status
	return f.payment, nil
}
func (f *fakeRepo) MarkPaymentFailedAndReleaseIdempotency(context.Context, string, string, string, string) error {
	f.markFailedCalled = true
	if f.payment != nil {
		f.payment.Status = domain.PaymentStatusFailed
	}
	return nil
}
func (f *fakeRepo) GetPaymentByID(_ context.Context, id string) (*domain.Payment, error) {
	if f.payment == nil || f.payment.ID != id {
		return nil, domain.ErrNotFound
	}
	return f.payment, nil
}
func (f *fakeRepo) GetPaymentByStripeIntentID(_ context.Context, piID string) (*domain.Payment, error) {
	if f.payment == nil || f.payment.StripePaymentIntentID == nil || *f.payment.StripePaymentIntentID != piID {
		return nil, domain.ErrNotFound
	}
	return f.payment, nil
}
func (f *fakeRepo) ClaimReconcileCooldown(context.Context, string, time.Duration, time.Duration) (bool, error) {
	return f.reconcileClaimed, nil
}
func (f *fakeRepo) ApplyReconciledState(_ context.Context, _ string, status domain.PaymentStatus, failureCode *string, card domain.CardMetadata, _ bool) (*domain.Payment, error) {
	f.payment.Status = status
	f.payment.FailureCode = failureCode
	f.payment.CardBrand = card.Brand
	f.payment.CardLast4 = card.Last4
	return f.payment, nil
}
func (f *fakeRepo) CommitWebhookEvent(_ context.Context, in domain.WebhookCommitInput) (bool, error) {
	if f.processedEvents == nil {
		f.processedEvents = make(map[string]bool)
	}
	if f.processedEvents[in.EventID] {
		return false, nil
	}
	f.processedEvents[in.EventID] = true
	if f.payment.Status == domain.PaymentStatusSucceeded {
		return false, nil
	}
	if in.StripeCreatedAt < f.payment.LastStripeEventCreatedAt {
		return false, nil
	}
	f.payment.Status = in.NewStatus
	f.payment.FailureCode = in.FailureCode
	if in.Card.Brand != nil {
		f.payment.CardBrand = in.Card.Brand
	}
	if in.Card.Last4 != nil {
		f.payment.CardLast4 = in.Card.Last4
	}
	f.payment.LastStripeEventCreatedAt = in.StripeCreatedAt
	f.webhookCommitted = append(f.webhookCommitted, in)
	return true, nil
}
func (f *fakeRepo) GetAdminOverview(context.Context, domain.AdminFilter) (*domain.AdminOverview, error) {
	return &domain.AdminOverview{Summary: domain.AdminSummary{Currency: "thb"}}, nil
}
func (f *fakeRepo) ClearTestData(context.Context) (*domain.ClearTestDataResult, error) {
	return &domain.ClearTestDataResult{Orders: 1, Payments: 1}, nil
}

func (f *fakeRepo) DeleteTestOrders(_ context.Context, orderIDs []string) (*domain.ClearTestDataResult, error) {
	return &domain.ClearTestDataResult{Orders: int64(len(orderIDs))}, nil
}

func signTestWebhook(payload []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%d,v1=%s", ts, sig)
}

func makeSignedStripeEvent(t *testing.T, secret, eventID, eventType, appEnv, paymentID, piID string, amount, amountReceived int64, latestCharge any, created int64) ([]byte, string) {
	t.Helper()
	piObj := map[string]any{
		"id":              piID,
		"object":          "payment_intent",
		"amount":          amount,
		"amount_received": amountReceived,
		"currency":        "thb",
		"livemode":        false,
		"metadata": map[string]string{
			"payment_id": paymentID,
			"app_env":    appEnv,
		},
	}
	if latestCharge != nil {
		piObj["latest_charge"] = latestCharge
	}
	if eventType == "payment_intent.payment_failed" {
		piObj["last_payment_error"] = map[string]any{
			"code":         "card_declined",
			"decline_code": "insufficient_funds",
		}
	}
	rawPI, err := json.Marshal(piObj)
	if err != nil {
		t.Fatalf("marshal pi: %v", err)
	}
	ev := map[string]any{
		"id":          eventID,
		"object":      "event",
		"api_version": stripe.APIVersion,
		"created":     created,
		"livemode":    false,
		"type":        eventType,
		"data": map[string]any{
			"object": json.RawMessage(rawPI),
		},
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	return payload, signTestWebhook(payload, secret, time.Now().Unix())
}

func TestPaymentService_CreateAndLiveClientSecretReplay(t *testing.T) {
	gw := gateway.NewMockGateway()
	order := &domain.Order{ID: "ord-1", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.OrderStatusUnpaid}
	payment := &domain.Payment{ID: "pay-1", OrderID: "ord-1", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.PaymentStatusCreating, CreatedAt: time.Now()}
	repo := &fakeRepo{
		order:   order,
		payment: payment,
		reserveResult: &domain.ReservePaymentResult{
			Order:      order,
			Payment:    payment,
			CreatedNew: true,
		},
	}

	svc := NewPaymentService(repo, gw, "test")
	out, err := svc.CreateOrReuseIntent(context.Background(), CreateIntentInput{
		OrderID:          "ord-1",
		OwnerSessionHash: "owner-1",
		IdempotencyKey:   "idem_key_0001",
		CardholderName:   "สมชาย ใจดี",
		Email:            "somchai@example.com",
	})
	if err != nil {
		t.Fatalf("CreateOrReuseIntent failed: %v", err)
	}
	if !out.CreatedNew || out.ClientSecret == nil || *out.ClientSecret == "" {
		t.Fatalf("expected new intent with clientSecret, got %+v", out)
	}

	// Authorized idempotent replay re-fetches live clientSecret while payable
	repo.reserveResult = &domain.ReservePaymentResult{
		Order:            order,
		Payment:          repo.payment,
		IdempotentReplay: true,
	}
	replay, err := svc.CreateOrReuseIntent(context.Background(), CreateIntentInput{
		OrderID:          "ord-1",
		OwnerSessionHash: "owner-1",
		IdempotencyKey:   "idem_key_0001",
		CardholderName:   "สมชาย ใจดี",
		Email:            "somchai@example.com",
	})
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if replay.CreatedNew || replay.ClientSecret == nil || *replay.ClientSecret != *out.ClientSecret {
		t.Fatalf("expected live re-fetched clientSecret on replay, got %+v", replay)
	}
}

func TestPaymentService_StaleCreatingLeaseRecovery(t *testing.T) {
	gw := gateway.NewMockGateway()
	order := &domain.Order{ID: "ord-2", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.OrderStatusUnpaid}

	// Case 1: < 20h stale lease replays deterministic Stripe key
	pRecent := &domain.Payment{ID: "pay-recent", OrderID: "ord-2", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.PaymentStatusCreating, CreatedAt: time.Now().Add(-5 * time.Minute)}
	repo := &fakeRepo{
		order:   order,
		payment: pRecent,
		reserveResult: &domain.ReservePaymentResult{
			Order:              order,
			Payment:            pRecent,
			StaleCreatingLease: true,
		},
	}
	svc := NewPaymentService(repo, gw, "test")
	out, err := svc.CreateOrReuseIntent(context.Background(), CreateIntentInput{
		OrderID:          "ord-2",
		OwnerSessionHash: "owner-1",
		IdempotencyKey:   "idem_stale_01",
		CardholderName:   "Somchai",
		Email:            "s@example.com",
	})
	if err != nil {
		t.Fatalf("expected <20h stale recovery to succeed, got %v", err)
	}
	if out.ClientSecret == nil {
		t.Fatal("expected recovered clientSecret")
	}

	// Case 2: >= 20h stale lease with no PI found marks payment failed
	pOld := &domain.Payment{ID: "pay-old-missing", OrderID: "ord-2", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.PaymentStatusCreating, CreatedAt: time.Now().Add(-25 * time.Hour)}
	repoOld := &fakeRepo{
		order:   order,
		payment: pOld,
		reserveResult: &domain.ReservePaymentResult{
			Order:              order,
			Payment:            pOld,
			StaleCreatingLease: true,
		},
	}
	svcOld := NewPaymentService(repoOld, gw, "test")
	_, err = svcOld.CreateOrReuseIntent(context.Background(), CreateIntentInput{
		OrderID:          "ord-2",
		OwnerSessionHash: "owner-1",
		IdempotencyKey:   "idem_stale_02",
		CardholderName:   "Somchai",
		Email:            "s@example.com",
	})
	if !errors.Is(err, domain.ErrPaymentInProgress) || !repoOld.markFailedCalled {
		t.Fatalf("expected >=20h missing PI to mark failed and return ErrPaymentInProgress, got err=%v markFailed=%v", err, repoOld.markFailedCalled)
	}
}

func TestWebhookService_MonotonicAndInvariants(t *testing.T) {
	const secret = "whsec_test_secret_1234567890"
	gw := gateway.NewMockGateway()
	piID := "pi_mock_000001"
	repo := &fakeRepo{
		payment: &domain.Payment{
			ID:                    "pay-w1",
			OrderID:               "ord-w1",
			OwnerSessionHash:      "owner-1",
			StripePaymentIntentID: &piID,
			AmountMinor:           19900,
			Currency:              "thb",
			Status:                domain.PaymentStatusRequiresPaymentMethod,
		},
	}
	svc := NewWebhookService(repo, gw, secret, "test")

	// 1. Foreign app_env ignored with nil (200 OK)
	foreignPayload, foreignSig := makeSignedStripeEvent(t, secret, "evt_foreign", "payment_intent.succeeded", "production", "pay-w1", piID, 19900, 19900, "ch_mock_000001", 100)
	if err := svc.ProcessStripeWebhook(context.Background(), foreignPayload, foreignSig); err != nil {
		t.Fatalf("foreign app_env should return nil, got %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusRequiresPaymentMethod {
		t.Fatalf("foreign env should not mutate payment status")
	}

	// 2. payment_failed keeps requires_payment_method + allowlisted failure_code
	failPayload, failSig := makeSignedStripeEvent(t, secret, "evt_fail_1", "payment_intent.payment_failed", "test", "pay-w1", piID, 19900, 0, nil, 110)
	if err := svc.ProcessStripeWebhook(context.Background(), failPayload, failSig); err != nil {
		t.Fatalf("payment_failed processing failed: %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusRequiresPaymentMethod {
		t.Fatalf("expected payment_failed to preserve requires_payment_method, got %s", repo.payment.Status)
	}
	if repo.payment.FailureCode == nil || *repo.payment.FailureCode != "insufficient_funds" {
		t.Fatalf("expected insufficient_funds failure code, got %v", repo.payment.FailureCode)
	}

	// 3. amount_received mismatch rejected with ErrInvalidWebhookPayload
	mismatchPayload, mismatchSig := makeSignedStripeEvent(t, secret, "evt_mismatch", "payment_intent.succeeded", "test", "pay-w1", piID, 19900, 10000, "ch_mock_000001", 120)
	if err := svc.ProcessStripeWebhook(context.Background(), mismatchPayload, mismatchSig); !errors.Is(err, ErrInvalidWebhookPayload) {
		t.Fatalf("expected ErrInvalidWebhookPayload on amount mismatch, got %v", err)
	}

	// 4. payment_intent.succeeded with unexpanded latest_charge ID fetches card metadata via gateway
	okPayload, okSig := makeSignedStripeEvent(t, secret, "evt_ok_1", "payment_intent.succeeded", "test", "pay-w1", piID, 19900, 19900, "ch_mock_000001", 130)
	if err := svc.ProcessStripeWebhook(context.Background(), okPayload, okSig); err != nil {
		t.Fatalf("succeeded webhook failed: %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusSucceeded {
		t.Fatalf("expected succeeded, got %s", repo.payment.Status)
	}
	if repo.payment.CardBrand == nil || *repo.payment.CardBrand != "visa" || repo.payment.CardLast4 == nil || *repo.payment.CardLast4 != "4242" {
		t.Fatalf("expected card metadata extracted from unexpanded latest_charge, got brand=%v last4=%v", repo.payment.CardBrand, repo.payment.CardLast4)
	}

	// 5. Late payment_failed after succeeded is safely ignored (terminal immunity)
	lateFailPayload, lateFailSig := makeSignedStripeEvent(t, secret, "evt_fail_late", "payment_intent.payment_failed", "test", "pay-w1", piID, 19900, 0, nil, 140)
	if err := svc.ProcessStripeWebhook(context.Background(), lateFailPayload, lateFailSig); err != nil {
		t.Fatalf("late payment_failed should return nil, got %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusSucceeded {
		t.Fatalf("terminal succeeded status must not regress, got %s", repo.payment.Status)
	}
}
