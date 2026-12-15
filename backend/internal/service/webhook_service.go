package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/webhook"
)

var (
	ErrInvalidWebhookSignature = errors.New("invalid webhook signature")
	ErrInvalidWebhookPayload   = errors.New("invalid webhook payload")
	ErrTransientWebhookError   = errors.New("transient webhook processing error")
)

// WebhookService verifies Stripe webhooks over raw bytes and commits state transitions atomically.
type WebhookService struct {
	repo          domain.Repository
	gateway       domain.PaymentGateway
	webhookSecret string
	appEnv        string
}

// NewWebhookService creates a WebhookService.
func NewWebhookService(repo domain.Repository, gw domain.PaymentGateway, webhookSecret, appEnv string) *WebhookService {
	return &WebhookService{
		repo:          repo,
		gateway:       gw,
		webhookSecret: webhookSecret,
		appEnv:        appEnv,
	}
}

// ProcessStripeWebhook verifies exact raw bytes against Stripe-Signature and commits state updates.
func (s *WebhookService) ProcessStripeWebhook(ctx context.Context, rawBody []byte, sigHeader string) error {
	if len(rawBody) == 0 || strings.TrimSpace(sigHeader) == "" {
		return ErrInvalidWebhookSignature
	}

	event, err := webhook.ConstructEventWithOptions(rawBody, sigHeader, s.webhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidWebhookSignature, err)
	}

	// Enforce Test Mode only (livemode == false).
	if event.Livemode {
		return nil
	}

	switch event.Type {
	case "payment_intent.succeeded",
		"payment_intent.payment_failed",
		"payment_intent.processing",
		"payment_intent.canceled":
		// handled below
	default:
		// Safely acknowledge unsubscribed events with 200 OK.
		return nil
	}

	var pi stripe.PaymentIntent
	if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}

	// Ignore events stamped for a different environment (prevents 3-day Stripe retry storms).
	if envTag := strings.TrimSpace(pi.Metadata["app_env"]); envTag != "" && !strings.EqualFold(envTag, s.appEnv) {
		return nil
	}

	// Primary lookup via metadata.payment_id, fallback to stripe_payment_intent_id.
	var payment *domain.Payment
	if pid := strings.TrimSpace(pi.Metadata["payment_id"]); pid != "" {
		payment, err = s.repo.GetPaymentByID(ctx, pid)
	} else {
		payment, err = s.repo.GetPaymentByStripeIntentID(ctx, pi.ID)
	}
	if errors.Is(err, domain.ErrNotFound) {
		// Payment not found in this environment; acknowledge with 200 to prevent infinite retries.
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTransientWebhookError, err)
	}

	// Verify currency invariant.
	if !strings.EqualFold(string(pi.Currency), domain.CurrencyTHB) {
		return nil
	}

	// Determine target canonical state and invariants.
	var (
		newStatus     domain.PaymentStatus
		failureCode   *string
		markOrderPaid bool
	)
	switch event.Type {
	case "payment_intent.succeeded":
		if pi.AmountReceived != payment.AmountMinor {
			return fmt.Errorf("%w: amount_received mismatch", ErrInvalidWebhookPayload)
		}
		newStatus = domain.PaymentStatusSucceeded
		markOrderPaid = true
	case "payment_intent.payment_failed":
		// Keep requires_payment_method so customer can retry another card on the same order.
		newStatus = domain.PaymentStatusRequiresPaymentMethod
		code := "card_declined"
		if pi.LastPaymentError != nil {
			rawCode := string(pi.LastPaymentError.Code)
			if pi.LastPaymentError.DeclineCode != "" {
				rawCode = string(pi.LastPaymentError.DeclineCode)
			}
			code = domain.NormalizeFailureCode(rawCode)
		}
		failureCode = &code
	case "payment_intent.processing":
		newStatus = domain.PaymentStatusProcessing
	case "payment_intent.canceled":
		newStatus = domain.PaymentStatusCanceled
	}

	// Extract masked card metadata OUTSIDE any DB transaction.
	cardMeta := extractWebhookCardMetadata(&pi)
	if (cardMeta.Brand == nil || cardMeta.Last4 == nil) && pi.LatestCharge != nil && pi.LatestCharge.ID != "" && s.gateway != nil {
		fetched, fetchErr := s.gateway.GetChargeCardMetadata(ctx, pi.LatestCharge.ID)
		if fetchErr != nil {
			// Return 503 on transient gateway failures when fetching unexpanded latest_charge on succeeded.
			if event.Type == "payment_intent.succeeded" && !errors.Is(fetchErr, domain.ErrNotFound) {
				return fmt.Errorf("%w: fetch latest_charge: %v", ErrTransientWebhookError, fetchErr)
			}
		} else if fetched != nil {
			cardMeta = *fetched
		}
	}

	_, err = s.repo.CommitWebhookEvent(ctx, domain.WebhookCommitInput{
		EventID:         event.ID,
		EventType:       string(event.Type),
		PaymentID:       payment.ID,
		StripeIntentID:  pi.ID,
		StripeCreatedAt: event.Created,
		NewStatus:       newStatus,
		FailureCode:     failureCode,
		Card:            cardMeta,
		MarkOrderPaid:   markOrderPaid,
	})
	if err != nil {
		return fmt.Errorf("%w: commit webhook: %v", ErrTransientWebhookError, err)
	}
	return nil
}

func extractWebhookCardMetadata(pi *stripe.PaymentIntent) domain.CardMetadata {
	var meta domain.CardMetadata
	if pi == nil || pi.LatestCharge == nil || pi.LatestCharge.PaymentMethodDetails == nil || pi.LatestCharge.PaymentMethodDetails.Card == nil {
		return meta
	}
	card := pi.LatestCharge.PaymentMethodDetails.Card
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
