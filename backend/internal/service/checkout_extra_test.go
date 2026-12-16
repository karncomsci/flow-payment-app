package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/gateway"
)

type stubStripeGateway struct {
	mode          string
	getIntent     *domain.GatewayIntent
	getErr        error
	createErr     error
	searchIntent  *domain.GatewayIntent
	searchErr     error
	chargeCard    *domain.CardMetadata
	chargeErr     error
}

func (s *stubStripeGateway) Mode() string { return s.mode }
func (s *stubStripeGateway) CreatePaymentIntent(_ context.Context, req domain.CreateIntentRequest) (*domain.GatewayIntent, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	return &domain.GatewayIntent{ID: "pi_stub_1", ClientSecret: "pi_stub_1_secret", Status: domain.PaymentStatusRequiresPaymentMethod, AmountMinor: req.AmountMinor, Currency: req.Currency}, nil
}
func (s *stubStripeGateway) GetPaymentIntent(context.Context, string, bool) (*domain.GatewayIntent, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.getIntent, nil
}
func (s *stubStripeGateway) SearchPaymentIntentByPaymentID(context.Context, string) (*domain.GatewayIntent, error) {
	if s.searchErr != nil {
		return nil, s.searchErr
	}
	return s.searchIntent, nil
}
func (s *stubStripeGateway) GetChargeCardMetadata(context.Context, string) (*domain.CardMetadata, error) {
	if s.chargeErr != nil {
		return nil, s.chargeErr
	}
	return s.chargeCard, nil
}
func (s *stubStripeGateway) CancelPaymentIntent(context.Context, string) error { return nil }

func TestCheckoutService_BootstrapAndSwitch(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewCheckoutService(repo)
	ctx := context.Background()

	// List catalog
	cat, err := svc.ListCatalog(ctx, domain.CatalogFilter{Limit: 10})
	if err != nil || cat.Total != 1 {
		t.Fatalf("ListCatalog failed: %+v %v", cat, err)
	}

	// First visit creates order
	out, err := svc.BootstrapOrUpdateSession(ctx, "owner-1", CheckoutSessionInput{})
	if err != nil || !out.CreatedNew || out.Order.SKUID != domain.DefaultSKUID {
		t.Fatalf("expected new order, got %+v %v", out, err)
	}

	// Second visit reuses existing order
	out2, err := svc.BootstrapOrUpdateSession(ctx, "owner-1", CheckoutSessionInput{})
	if err != nil || out2.CreatedNew {
		t.Fatalf("expected existing order reused, got %+v %v", out2, err)
	}

	// Switch SKU on unpaid order
	out3, err := svc.BootstrapOrUpdateSession(ctx, "owner-1", CheckoutSessionInput{SKUID: "sku_demo_thb_001"})
	if err != nil || out3.Order.SKUID != "sku_demo_thb_001" {
		t.Fatalf("expected switched SKU, got %+v %v", out3, err)
	}

	// Start New Order creates fresh order
	out4, err := svc.BootstrapOrUpdateSession(ctx, "owner-1", CheckoutSessionInput{SKUID: "sku_demo_thb_002", StartNew: true})
	if err != nil || !out4.CreatedNew || out4.Order.SKUID != "sku_demo_thb_002" {
		t.Fatalf("expected fresh order with startNew=true, got %+v %v", out4, err)
	}
}

func TestCheckoutService_MultiItemQuantities(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewCheckoutService(repo)
	ctx := context.Background()

	out, err := svc.BootstrapOrUpdateSession(ctx, "owner-multi", CheckoutSessionInput{
		StartNew: true,
		Items: []CheckoutItemRequest{
			{SKUID: "sku_demo_thb_001", Quantity: 2},
			{SKUID: "sku_demo_thb_002", Quantity: 3},
		},
	})
	if err != nil || !out.CreatedNew {
		t.Fatalf("create multi-item order failed: %+v %v", out, err)
	}
	if len(out.Order.Items) != 2 || out.Order.AmountMinor != 19900*5 {
		t.Fatalf("expected 2 items totaling %d, got %+v", 19900*5, out.Order)
	}

	// Identical cart is a no-op reuse
	out2, err := svc.BootstrapOrUpdateSession(ctx, "owner-multi", CheckoutSessionInput{
		Items: []CheckoutItemRequest{
			{SKUID: "sku_demo_thb_001", Quantity: 2},
			{SKUID: "sku_demo_thb_002", Quantity: 3},
		},
	})
	if err != nil || out2.CreatedNew || out2.Order.AmountMinor != 19900*5 {
		t.Fatalf("expected unchanged cart reuse, got %+v %v", out2, err)
	}

	// Update quantities and add duplicate SKU entries (aggregated)
	out3, err := svc.BootstrapOrUpdateSession(ctx, "owner-multi", CheckoutSessionInput{
		Items: []CheckoutItemRequest{
			{SKUID: "sku_demo_thb_001", Quantity: 1},
			{SKUID: "sku_demo_thb_001", Quantity: 1},
			{SKUID: "sku_demo_thb_002", Quantity: 4},
		},
	})
	if err != nil || len(out3.Order.Items) != 2 || out3.Order.AmountMinor != 19900*6 {
		t.Fatalf("expected updated cart total %d, got %+v %v", 19900*6, out3, err)
	}

	// Invalid quantities / empty item lists rejected
	for _, in := range []CheckoutSessionInput{
		{Items: []CheckoutItemRequest{}},
		{Items: []CheckoutItemRequest{{SKUID: "sku_demo_thb_001", Quantity: 0}}},
		{Items: []CheckoutItemRequest{{SKUID: "sku_demo_thb_001", Quantity: domain.MaxItemQuantity + 1}}},
		{StartNew: true, Items: []CheckoutItemRequest{}},
	} {
		if _, err := svc.BootstrapOrUpdateSession(ctx, "owner-multi", in); !errors.Is(err, domain.ErrInvalidOrderItems) {
			t.Fatalf("expected ErrInvalidOrderItems for %+v, got %v", in, err)
		}
	}
}

func TestPaymentService_GetStatusReconciliationAndErrors(t *testing.T) {
	piID := "pi_rec_1"
	brand := "mastercard"
	last4 := "5100"
	repo := &fakeRepo{
		reconcileClaimed: true,
		payment: &domain.Payment{
			ID:                    "pay-rec-1",
			OrderID:               "ord-rec-1",
			OwnerSessionHash:      "owner-1",
			StripePaymentIntentID: &piID,
			CardholderName:        "Somchai",
			Email:                 "s@example.com",
			AmountMinor:           19900,
			Currency:              "thb",
			Status:                domain.PaymentStatusProcessing,
			UpdatedAt:             time.Now().Add(-30 * time.Second),
		},
	}
	gw := &stubStripeGateway{
		mode: "stripe",
		getIntent: &domain.GatewayIntent{
			ID:             piID,
			Status:         domain.PaymentStatusSucceeded,
			AmountMinor:    19900,
			AmountReceived: 19900,
			Currency:       "thb",
			Livemode:       false,
			Card:           domain.CardMetadata{Brand: &brand, Last4: &last4},
		},
	}

	svc := NewPaymentService(repo, gw, "test")

	// Wrong owner -> ErrForbidden
	if _, err := svc.GetPaymentStatusForOwner(context.Background(), "pay-rec-1", "other-owner"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	// Owner triggers bounded stripe reconciliation
	dto, err := svc.GetPaymentStatusForOwner(context.Background(), "pay-rec-1", "owner-1")
	if err != nil {
		t.Fatalf("GetPaymentStatusForOwner failed: %v", err)
	}
	if dto.Status != domain.PaymentStatusSucceeded || dto.CardLast4 == nil || *dto.CardLast4 != "5100" {
		t.Fatalf("expected reconciled succeeded DTO, got %+v", dto)
	}

	// Validation error on CreateOrReuseIntent
	if _, err := svc.CreateOrReuseIntent(context.Background(), CreateIntentInput{}); err == nil {
		t.Fatal("expected validation error")
	}

	// Gateway create error marks payment failed
	repoErr := &fakeRepo{
		order:   &domain.Order{ID: "ord-err", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb"},
		payment: &domain.Payment{ID: "pay-err", OrderID: "ord-err", OwnerSessionHash: "owner-1", AmountMinor: 19900, Currency: "thb", Status: domain.PaymentStatusCreating},
	}
	repoErr.reserveResult = &domain.ReservePaymentResult{Order: repoErr.order, Payment: repoErr.payment, CreatedNew: true}
	svcErr := NewPaymentService(repoErr, &stubStripeGateway{mode: "stripe", createErr: errors.New("stripe down")}, "test")
	if _, err := svcErr.CreateOrReuseIntent(context.Background(), CreateIntentInput{
		OrderID: "ord-err", OwnerSessionHash: "owner-1", IdempotencyKey: "idem_err_0001", CardholderName: "Somchai", Email: "s@example.com",
	}); err == nil || !repoErr.markFailedCalled {
		t.Fatalf("expected gateway error to mark failed, got err=%v markFailed=%v", err, repoErr.markFailedCalled)
	}
}

func TestWebhookService_AdditionalBranches(t *testing.T) {
	const secret = "whsec_extra_branches_12345"
	gw := gateway.NewMockGateway()
	piID := "pi_branch_1"
	repo := &fakeRepo{
		payment: &domain.Payment{
			ID: "pay-b1", OrderID: "ord-b1", OwnerSessionHash: "owner-1",
			StripePaymentIntentID: &piID, AmountMinor: 19900, Currency: "thb",
			Status: domain.PaymentStatusRequiresPaymentMethod,
		},
	}
	svc := NewWebhookService(repo, gw, secret, "test")

	// Empty / invalid signature
	if err := svc.ProcessStripeWebhook(context.Background(), nil, ""); !errors.Is(err, ErrInvalidWebhookSignature) {
		t.Fatalf("expected ErrInvalidWebhookSignature, got %v", err)
	}
	if err := svc.ProcessStripeWebhook(context.Background(), []byte(`{}`), "t=1,v1=bad"); !errors.Is(err, ErrInvalidWebhookSignature) {
		t.Fatalf("expected ErrInvalidWebhookSignature, got %v", err)
	}

	// processing and canceled events
	procBody, procSig := makeSignedStripeEvent(t, secret, "evt_proc_1", "payment_intent.processing", "test", "pay-b1", piID, 19900, 0, nil, 100)
	if err := svc.ProcessStripeWebhook(context.Background(), procBody, procSig); err != nil {
		t.Fatalf("processing event failed: %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusProcessing {
		t.Fatalf("expected processing, got %s", repo.payment.Status)
	}

	cancelBody, cancelSig := makeSignedStripeEvent(t, secret, "evt_cancel_1", "payment_intent.canceled", "test", "pay-b1", piID, 19900, 0, nil, 110)
	if err := svc.ProcessStripeWebhook(context.Background(), cancelBody, cancelSig); err != nil {
		t.Fatalf("canceled event failed: %v", err)
	}
	if repo.payment.Status != domain.PaymentStatusCanceled {
		t.Fatalf("expected canceled, got %s", repo.payment.Status)
	}

	// Unsubscribed event ignored cleanly
	otherBody, otherSig := makeSignedStripeEvent(t, secret, "evt_other_1", "charge.refunded", "test", "pay-b1", piID, 19900, 0, nil, 120)
	if err := svc.ProcessStripeWebhook(context.Background(), otherBody, otherSig); err != nil {
		t.Fatalf("unsubscribed event should return nil, got %v", err)
	}

	// Transient charge lookup failure on succeeded -> ErrTransientWebhookError (503)
	repo.payment.Status = domain.PaymentStatusRequiresPaymentMethod
	svcTransient := NewWebhookService(repo, &stubStripeGateway{mode: "stripe", chargeErr: errors.New("timeout")}, secret, "test")
	okBody, okSig := makeSignedStripeEvent(t, secret, "evt_ok_trans", "payment_intent.succeeded", "test", "pay-b1", piID, 19900, 19900, "ch_transient_1", 130)
	if err := svcTransient.ProcessStripeWebhook(context.Background(), okBody, okSig); !errors.Is(err, ErrTransientWebhookError) {
		t.Fatalf("expected ErrTransientWebhookError on charge fetch timeout, got %v", err)
	}
}
