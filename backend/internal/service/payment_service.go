package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/domain"
)

const (
	defaultCreatingLease     = 20 * time.Second
	stripeIdempotencyWindow  = 20 * time.Hour
	reconcileMinUpdatedAge   = 10 * time.Second
	reconcileCooldownWindow  = 12 * time.Second
)

// CreateIntentInput is validated input for POST /api/v1/payments/intents.
type CreateIntentInput struct {
	OrderID          string
	OwnerSessionHash string
	IdempotencyKey   string
	CardholderName   string
	Email            string
}

// CreateIntentOutput is the allowlisted DTO returned by POST /api/v1/payments/intents.
type CreateIntentOutput struct {
	TransactionID string               `json:"transactionId"`
	OrderID       string               `json:"orderId"`
	ClientSecret  *string              `json:"clientSecret"`
	AmountMinor   int64                `json:"amountMinor"`
	Currency      string               `json:"currency"`
	Status        domain.PaymentStatus `json:"status"`
	CreatedNew    bool                 `json:"-"`
}

// PaymentStatusDTO is the allowlisted DTO returned by GET /api/v1/payments/:id.
// Explicitly omits card expiration date (FR-014) and clientSecret.
type PaymentStatusDTO struct {
	TransactionID  string               `json:"transactionId"`
	OrderID        string               `json:"orderId"`
	Status         domain.PaymentStatus `json:"status"`
	AmountMinor    int64                `json:"amountMinor"`
	Currency       string               `json:"currency"`
	CardholderName string               `json:"cardholderName"`
	Email          string               `json:"email"`
	CardBrand      *string              `json:"cardBrand"`
	CardLast4      *string              `json:"cardLast4"`
	FailureMessage *string              `json:"failureMessage"`
	UpdatedAt      time.Time            `json:"updatedAt"`
}

// PaymentService coordinates DB-first payment reservation, live clientSecret replay, and bounded reconciliation.
type PaymentService struct {
	repo          domain.Repository
	gateway       domain.PaymentGateway
	appEnv        string
	creatingLease time.Duration
	nowFn         func() time.Time
}

// NewPaymentService constructs a PaymentService.
func NewPaymentService(repo domain.Repository, gw domain.PaymentGateway, appEnv string) *PaymentService {
	return &PaymentService{
		repo:          repo,
		gateway:       gw,
		appEnv:        appEnv,
		creatingLease: defaultCreatingLease,
		nowFn:         time.Now,
	}
}

func (s *PaymentService) CreateOrReuseIntent(ctx context.Context, in CreateIntentInput) (*CreateIntentOutput, error) {
	errs := make(ValidationErrors)
	orderID := strings.TrimSpace(in.OrderID)
	if orderID == "" {
		errs["orderId"] = "Order ID is required."
	}
	normName, nameErr := ValidateCardholderName(in.CardholderName)
	if nameErr != "" {
		errs["cardholderName"] = nameErr
	}
	normEmail, emailErr := ValidateEmail(in.Email)
	if emailErr != "" {
		errs["email"] = emailErr
	}
	idemKey, idemErr := ValidateIdempotencyKey(in.IdempotencyKey)
	if idemErr != "" {
		errs["idempotencyKey"] = idemErr
	}
	if len(errs) > 0 {
		return nil, errs
	}

	reqHash := computeRequestHash(orderID, normName, normEmail)

	// 1. DB-first atomic reservation (no Stripe HTTP inside DB transaction).
	res, err := s.repo.ReservePayment(ctx, domain.ReservePaymentInput{
		OrderID:          orderID,
		OwnerSessionHash: in.OwnerSessionHash,
		IdempotencyKey:   idemKey,
		RequestHash:      reqHash,
		CardholderName:   normName,
		Email:            normEmail,
	}, s.creatingLease)
	if err != nil {
		return nil, err
	}

	// 2. Stale 'creating' lease recovery (< 20h deterministic Stripe key replay vs >= 20h Search reconciliation).
	if res.StaleCreatingLease {
		return s.recoverStaleCreatingLease(ctx, res.Order, res.Payment, in.OwnerSessionHash, idemKey)
	}

	// 3. Brand new reservation: call Stripe outside any DB transaction.
	if res.CreatedNew {
		gwIntent, gwErr := s.gateway.CreatePaymentIntent(ctx, domain.CreateIntentRequest{
			PaymentID:      res.Payment.ID,
			OrderID:        res.Order.ID,
			AmountMinor:    res.Order.AmountMinor,
			Currency:       res.Order.Currency,
			CardholderName: normName,
			Email:          normEmail,
			AppEnv:         s.appEnv,
			IdempotencyKey: "pi_reserve_" + res.Payment.ID,
		})
		if gwErr != nil {
			_ = s.repo.MarkPaymentFailedAndReleaseIdempotency(ctx, res.Payment.ID, in.OwnerSessionHash, idemKey, "processing_error")
			return nil, fmt.Errorf("gateway create payment intent: %w", gwErr)
		}

		updated, attachErr := s.repo.AttachStripeIntent(ctx, res.Payment.ID, in.OwnerSessionHash, idemKey, gwIntent.ID, gwIntent.Status)
		if attachErr != nil {
			return nil, attachErr
		}
		var secretPtr *string
		if updated.Status.IsPayable() && gwIntent.ClientSecret != "" {
			sec := gwIntent.ClientSecret
			secretPtr = &sec
		}
		return &CreateIntentOutput{
			TransactionID: updated.ID,
			OrderID:       updated.OrderID,
			ClientSecret:  secretPtr,
			AmountMinor:   updated.AmountMinor,
			Currency:      updated.Currency,
			Status:        updated.Status,
			CreatedNew:    true,
		}, nil
	}

	// 4. Authorized replay / existing active payment: re-fetch clientSecret live ONLY while payable.
	var secretPtr *string
	if res.Payment.Status.IsPayable() && res.Payment.StripePaymentIntentID != nil {
		gwIntent, gwErr := s.gateway.GetPaymentIntent(ctx, *res.Payment.StripePaymentIntentID, false)
		if gwErr == nil && gwIntent.Status.IsPayable() && gwIntent.ClientSecret != "" {
			sec := gwIntent.ClientSecret
			secretPtr = &sec
		}
	}

	return &CreateIntentOutput{
		TransactionID: res.Payment.ID,
		OrderID:       res.Payment.OrderID,
		ClientSecret:  secretPtr,
		AmountMinor:   res.Payment.AmountMinor,
		Currency:      res.Payment.Currency,
		Status:        res.Payment.Status,
		CreatedNew:    false,
	}, nil
}

func (s *PaymentService) recoverStaleCreatingLease(ctx context.Context, order *domain.Order, p *domain.Payment, ownerHash, idemKey string) (*CreateIntentOutput, error) {
	age := s.nowFn().Sub(p.CreatedAt)
	if age < stripeIdempotencyWindow {
		// Within Stripe's 24h idempotency window: safely replay the exact deterministic Stripe key.
		gwIntent, err := s.gateway.CreatePaymentIntent(ctx, domain.CreateIntentRequest{
			PaymentID:      p.ID,
			OrderID:        order.ID,
			AmountMinor:    order.AmountMinor,
			Currency:       order.Currency,
			CardholderName: p.CardholderName,
			Email:          p.Email,
			AppEnv:         s.appEnv,
			IdempotencyKey: "pi_reserve_" + p.ID,
		})
		if err != nil {
			return nil, fmt.Errorf("reconcile stale creating lease (<20h): %w", err)
		}
		updated, attachErr := s.repo.AttachStripeIntent(ctx, p.ID, ownerHash, idemKey, gwIntent.ID, gwIntent.Status)
		if attachErr != nil {
			return nil, attachErr
		}
		var secretPtr *string
		if updated.Status.IsPayable() && gwIntent.ClientSecret != "" {
			sec := gwIntent.ClientSecret
			secretPtr = &sec
		}
		return &CreateIntentOutput{
			TransactionID: updated.ID,
			OrderID:       updated.OrderID,
			ClientSecret:  secretPtr,
			AmountMinor:   updated.AmountMinor,
			Currency:      updated.Currency,
			Status:        updated.Status,
			CreatedNew:    false,
		}, nil
	}

	// >= 20h: search Stripe by metadata.payment_id to determine if a PI exists.
	gwIntent, err := s.gateway.SearchPaymentIntentByPaymentID(ctx, p.ID)
	if errors.Is(err, domain.ErrNotFound) {
		_ = s.repo.MarkPaymentFailedAndReleaseIdempotency(ctx, p.ID, ownerHash, idemKey, "processing_error")
		return nil, domain.ErrPaymentInProgress
	}
	if err != nil {
		return nil, fmt.Errorf("reconcile stale creating lease (>=20h): %w", err)
	}
	updated, attachErr := s.repo.AttachStripeIntent(ctx, p.ID, ownerHash, idemKey, gwIntent.ID, gwIntent.Status)
	if attachErr != nil {
		return nil, attachErr
	}
	var secretPtr *string
	if updated.Status.IsPayable() && gwIntent.ClientSecret != "" {
		sec := gwIntent.ClientSecret
		secretPtr = &sec
	}
	return &CreateIntentOutput{
		TransactionID: updated.ID,
		OrderID:       updated.OrderID,
		ClientSecret:  secretPtr,
		AmountMinor:   updated.AmountMinor,
		Currency:      updated.Currency,
		Status:        updated.Status,
		CreatedNew:    false,
	}, nil
}

func (s *PaymentService) GetPaymentStatusForOwner(ctx context.Context, paymentID, ownerSessionHash string) (*PaymentStatusDTO, error) {
	p, err := s.repo.GetPaymentByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	if p.OwnerSessionHash != ownerSessionHash {
		return nil, domain.ErrForbidden
	}

	// Bounded DB-cooled reconciliation fallback ONLY in stripe mode (strictly disabled in mock mode).
	if s.gateway != nil && s.gateway.Mode() == "stripe" && !p.Status.IsTerminal() && p.StripePaymentIntentID != nil {
		claimed, claimErr := s.repo.ClaimReconcileCooldown(ctx, p.ID, reconcileMinUpdatedAge, reconcileCooldownWindow)
		if claimErr == nil && claimed {
			if gwIntent, gwErr := s.gateway.GetPaymentIntent(ctx, *p.StripePaymentIntentID, true); gwErr == nil {
				if !gwIntent.Livemode && strings.EqualFold(gwIntent.Currency, domain.CurrencyTHB) {
					markPaid := false
					newStatus := gwIntent.Status
					if newStatus == domain.PaymentStatusSucceeded {
						if gwIntent.AmountReceived == p.AmountMinor {
							markPaid = true
						} else {
							newStatus = p.Status
						}
					}
					if updated, updErr := s.repo.ApplyReconciledState(ctx, p.ID, newStatus, gwIntent.FailureCode, gwIntent.Card, markPaid); updErr == nil {
						p = updated
					}
				}
			}
		}
	}

	return toPaymentStatusDTO(p), nil
}

func toPaymentStatusDTO(p *domain.Payment) *PaymentStatusDTO {
	return &PaymentStatusDTO{
		TransactionID:  p.ID,
		OrderID:        p.OrderID,
		Status:         p.Status,
		AmountMinor:    p.AmountMinor,
		Currency:       p.Currency,
		CardholderName: p.CardholderName,
		Email:          p.Email,
		CardBrand:      p.CardBrand,
		CardLast4:      p.CardLast4,
		FailureMessage: domain.SafeFailureMessage(p.FailureCode),
		UpdatedAt:      p.UpdatedAt,
	}
}

func computeRequestHash(orderID, normName, normEmail string) string {
	sum := sha256.Sum256([]byte(orderID + "|" + normName + "|" + normEmail))
	return hex.EncodeToString(sum[:])
}
