package gateway

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/flow-payment-app/backend/internal/domain"
)

// MockGateway is an in-memory PaymentGateway strictly for development/test and Playwright checkout-mock E2E.
// Startup config guards ensure this can never be instantiated when VERCEL=1 or APP_ENV=production.
type MockGateway struct {
	mu            sync.RWMutex
	intents       map[string]*domain.GatewayIntent
	byPaymentID   map[string]string
	charges       map[string]domain.CardMetadata
	seq           int64
}

// NewMockGateway creates an initialized MockGateway.
func NewMockGateway() *MockGateway {
	return &MockGateway{
		intents:     make(map[string]*domain.GatewayIntent),
		byPaymentID: make(map[string]string),
		charges:     make(map[string]domain.CardMetadata),
	}
}

func (g *MockGateway) Mode() string {
	return "mock"
}

func (g *MockGateway) CreatePaymentIntent(_ context.Context, req domain.CreateIntentRequest) (*domain.GatewayIntent, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if existingID, ok := g.byPaymentID[req.PaymentID]; ok {
		if existing, exists := g.intents[existingID]; exists {
			cp := *existing
			return &cp, nil
		}
	}

	g.seq++
	intentID := fmt.Sprintf("pi_mock_%06d", g.seq)
	secret := fmt.Sprintf("%s_secret_mock_%06d", intentID, g.seq)
	chargeID := fmt.Sprintf("ch_mock_%06d", g.seq)

	brand := "visa"
	last4 := "4242"
	expMonth := int16(12)
	expYear := int16(2030)
	g.charges[chargeID] = domain.CardMetadata{
		Brand:    &brand,
		Last4:    &last4,
		ExpMonth: &expMonth,
		ExpYear:  &expYear,
	}

	intent := &domain.GatewayIntent{
		ID:           intentID,
		ClientSecret: secret,
		Status:       domain.PaymentStatusRequiresPaymentMethod,
		AmountMinor:  req.AmountMinor,
		Currency:     strings.ToLower(req.Currency),
		Livemode:     false,
		Metadata: map[string]string{
			"payment_id": req.PaymentID,
			"order_id":   req.OrderID,
			"app_env":    req.AppEnv,
		},
		LatestChargeID: chargeID,
	}
	g.intents[intentID] = intent
	g.byPaymentID[req.PaymentID] = intentID

	cp := *intent
	return &cp, nil
}

func (g *MockGateway) GetPaymentIntent(_ context.Context, stripeIntentID string, expandLatestCharge bool) (*domain.GatewayIntent, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	intent, ok := g.intents[stripeIntentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *intent
	if expandLatestCharge && cp.LatestChargeID != "" {
		if card, ok := g.charges[cp.LatestChargeID]; ok {
			cp.Card = card
		}
	}
	return &cp, nil
}

func (g *MockGateway) SearchPaymentIntentByPaymentID(_ context.Context, paymentID string) (*domain.GatewayIntent, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	intentID, ok := g.byPaymentID[paymentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	intent, ok := g.intents[intentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *intent
	return &cp, nil
}

func (g *MockGateway) GetChargeCardMetadata(_ context.Context, chargeID string) (*domain.CardMetadata, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if card, ok := g.charges[chargeID]; ok {
		cp := card
		return &cp, nil
	}
	// Deterministic fallback for ch_mock_* webhook fixtures created externally in Playwright tests.
	if strings.HasPrefix(chargeID, "ch_mock_") {
		brand := "visa"
		last4 := "4242"
		expMonth := int16(12)
		expYear := int16(2030)
		return &domain.CardMetadata{
			Brand:    &brand,
			Last4:    &last4,
			ExpMonth: &expMonth,
			ExpYear:  &expYear,
		}, nil
	}
	return nil, domain.ErrNotFound
}

func (g *MockGateway) CancelPaymentIntent(_ context.Context, stripeIntentID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	intent, ok := g.intents[stripeIntentID]
	if !ok {
		return domain.ErrNotFound
	}
	intent.Status = domain.PaymentStatusCanceled
	return nil
}
