package gateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/charge"
	"github.com/stripe/stripe-go/v81/paymentintent"
)

// StripeGateway implements domain.PaymentGateway using github.com/stripe/stripe-go/v81.
type StripeGateway struct {
	secretKey string
}

// NewStripeGateway initializes a Stripe v81 gateway client.
func NewStripeGateway(secretKey string) *StripeGateway {
	stripe.Key = secretKey
	return &StripeGateway{secretKey: secretKey}
}

func (g *StripeGateway) Mode() string {
	return "stripe"
}

func (g *StripeGateway) CreatePaymentIntent(ctx context.Context, req domain.CreateIntentRequest) (*domain.GatewayIntent, error) {
	params := &stripe.PaymentIntentParams{
		Amount:             stripe.Int64(req.AmountMinor),
		Currency:           stripe.String(strings.ToLower(req.Currency)),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		CaptureMethod:      stripe.String(string(stripe.PaymentIntentCaptureMethodAutomatic)),
		ReceiptEmail:       stripe.String(req.Email),
		Description:        stripe.String(fmt.Sprintf("Order %s", req.OrderID)),
	}
	params.Context = ctx
	params.AddMetadata("payment_id", req.PaymentID)
	params.AddMetadata("order_id", req.OrderID)
	params.AddMetadata("app_env", req.AppEnv)
	if req.IdempotencyKey != "" {
		params.SetIdempotencyKey(req.IdempotencyKey)
	}

	pi, err := paymentintent.New(params)
	if err != nil {
		return nil, fmt.Errorf("stripe create payment intent: %w", err)
	}
	return mapStripeIntent(pi), nil
}

func (g *StripeGateway) GetPaymentIntent(ctx context.Context, stripeIntentID string, expandLatestCharge bool) (*domain.GatewayIntent, error) {
	params := &stripe.PaymentIntentParams{}
	params.Context = ctx
	if expandLatestCharge {
		params.AddExpand("latest_charge")
	}
	pi, err := paymentintent.Get(stripeIntentID, params)
	if err != nil {
		return nil, fmt.Errorf("stripe get payment intent: %w", err)
	}
	return mapStripeIntent(pi), nil
}

func (g *StripeGateway) SearchPaymentIntentByPaymentID(ctx context.Context, paymentID string) (*domain.GatewayIntent, error) {
	params := &stripe.PaymentIntentSearchParams{
		SearchParams: stripe.SearchParams{
			Query: fmt.Sprintf("metadata['payment_id']:'%s'", paymentID),
			Limit: stripe.Int64(1),
		},
	}
	params.Context = ctx
	iter := paymentintent.Search(params)
	if iter.Next() {
		return mapStripeIntent(iter.PaymentIntent()), nil
	}
	if err := iter.Err(); err != nil {
		return nil, fmt.Errorf("stripe search payment intent: %w", err)
	}
	return nil, domain.ErrNotFound
}

func (g *StripeGateway) GetChargeCardMetadata(ctx context.Context, chargeID string) (*domain.CardMetadata, error) {
	params := &stripe.ChargeParams{}
	params.Context = ctx
	ch, err := charge.Get(chargeID, params)
	if err != nil {
		return nil, fmt.Errorf("stripe get charge: %w", err)
	}
	meta := extractCardFromCharge(ch)
	return &meta, nil
}

func (g *StripeGateway) CancelPaymentIntent(ctx context.Context, stripeIntentID string) error {
	params := &stripe.PaymentIntentCancelParams{}
	params.Context = ctx
	_, err := paymentintent.Cancel(stripeIntentID, params)
	if err != nil {
		return fmt.Errorf("stripe cancel payment intent: %w", err)
	}
	return nil
}

func mapStripeIntent(pi *stripe.PaymentIntent) *domain.GatewayIntent {
	if pi == nil {
		return nil
	}
	out := &domain.GatewayIntent{
		ID:             pi.ID,
		ClientSecret:   pi.ClientSecret,
		Status:         MapStripeStatus(pi.Status),
		AmountMinor:    pi.Amount,
		AmountReceived: pi.AmountReceived,
		Currency:       strings.ToLower(string(pi.Currency)),
		Livemode:       pi.Livemode,
		Metadata:       pi.Metadata,
	}
	if pi.LastPaymentError != nil {
		rawCode := string(pi.LastPaymentError.Code)
		if pi.LastPaymentError.DeclineCode != "" {
			rawCode = string(pi.LastPaymentError.DeclineCode)
		}
		code := domain.NormalizeFailureCode(rawCode)
		out.FailureCode = &code
	}
	if pi.LatestCharge != nil {
		out.LatestChargeID = pi.LatestCharge.ID
		out.Card = extractCardFromCharge(pi.LatestCharge)
	}
	return out
}

func extractCardFromCharge(ch *stripe.Charge) domain.CardMetadata {
	var meta domain.CardMetadata
	if ch == nil || ch.PaymentMethodDetails == nil || ch.PaymentMethodDetails.Card == nil {
		return meta
	}
	card := ch.PaymentMethodDetails.Card
	if card.Brand != "" {
		b := strings.ToLower(string(card.Brand))
		meta.Brand = &b
	}
	if card.Last4 != "" {
		l4 := card.Last4
		meta.Last4 = &l4
	}
	if card.ExpMonth >= 1 && card.ExpMonth <= 12 {
		m := int16(card.ExpMonth)
		meta.ExpMonth = &m
	}
	if card.ExpYear >= 2024 {
		y := int16(card.ExpYear)
		meta.ExpYear = &y
	}
	return meta
}

// MapStripeStatus converts Stripe PaymentIntentStatus into the canonical 7-state PaymentStatus.
func MapStripeStatus(status stripe.PaymentIntentStatus) domain.PaymentStatus {
	switch status {
	case stripe.PaymentIntentStatusRequiresPaymentMethod, stripe.PaymentIntentStatusRequiresConfirmation:
		return domain.PaymentStatusRequiresPaymentMethod
	case stripe.PaymentIntentStatusRequiresAction:
		return domain.PaymentStatusRequiresAction
	case stripe.PaymentIntentStatusProcessing:
		return domain.PaymentStatusProcessing
	case stripe.PaymentIntentStatusSucceeded:
		return domain.PaymentStatusSucceeded
	case stripe.PaymentIntentStatusCanceled:
		return domain.PaymentStatusCanceled
	default:
		return domain.PaymentStatusRequiresPaymentMethod
	}
}
