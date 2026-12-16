package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound              = errors.New("resource not found")
	ErrForbidden             = errors.New("forbidden")
	ErrOrderAlreadyPaid      = errors.New("order already paid")
	ErrOrderHasActivePayment = errors.New("order has active payment")
	ErrPaymentInProgress     = errors.New("payment creation in progress")
	ErrIdempotencyMismatch   = errors.New("idempotency key reused with different payload")
	ErrIdempotencyInFlight   = errors.New("idempotency key request is in progress")
	ErrDuplicateWebhook      = errors.New("webhook event already processed")
	ErrInvalidOrderItems     = errors.New("invalid order items")
	ErrOrderAmountOutOfRange = errors.New("order amount out of range")
)

// CardMetadata contains non-sensitive card details extracted from Stripe's latest_charge.
type CardMetadata struct {
	Brand    *string
	Last4    *string
	ExpMonth *int16
	ExpYear  *int16
}

// CreateIntentRequest is passed to PaymentGateway.CreatePaymentIntent.
type CreateIntentRequest struct {
	PaymentID      string
	OrderID        string
	AmountMinor    int64
	Currency       string
	CardholderName string
	Email          string
	AppEnv         string
	IdempotencyKey string
}

// GatewayIntent represents normalized payment intent state returned by Stripe or MockGateway.
type GatewayIntent struct {
	ID             string
	ClientSecret   string
	Status         PaymentStatus
	AmountMinor    int64
	AmountReceived int64
	Currency       string
	Livemode       bool
	Metadata       map[string]string
	FailureCode    *string
	Card           CardMetadata
	LatestChargeID string
}

// PaymentGateway abstracts Stripe v81 and dev/test MockGateway.
type PaymentGateway interface {
	CreatePaymentIntent(ctx context.Context, req CreateIntentRequest) (*GatewayIntent, error)
	GetPaymentIntent(ctx context.Context, stripeIntentID string, expandLatestCharge bool) (*GatewayIntent, error)
	SearchPaymentIntentByPaymentID(ctx context.Context, paymentID string) (*GatewayIntent, error)
	GetChargeCardMetadata(ctx context.Context, chargeID string) (*CardMetadata, error)
	CancelPaymentIntent(ctx context.Context, stripeIntentID string) error
	Mode() string
}

// ReservePaymentInput is passed to Repository.ReservePayment.
type ReservePaymentInput struct {
	OrderID          string
	OwnerSessionHash string
	IdempotencyKey   string
	RequestHash      string
	CardholderName   string
	Email            string
}

// ReservePaymentResult describes the outcome of atomic DB-first reservation.
type ReservePaymentResult struct {
	Order              *Order
	Payment            *Payment
	CreatedNew         bool
	ReusedExisting     bool
	IdempotentReplay   bool
	StaleCreatingLease bool
}

// WebhookCommitInput carries all fields for atomic webhook deduplication + payment/order update.
type WebhookCommitInput struct {
	EventID         string
	EventType       string
	PaymentID       string
	StripeIntentID  string
	StripeCreatedAt int64
	NewStatus       PaymentStatus
	FailureCode     *string
	Card            CardMetadata
	MarkOrderPaid   bool
}

// Repository defines persistence operations backed by PostgreSQL.
type Repository interface {
	Ping(ctx context.Context) error

	// Catalog
	ListCatalogSKUs(ctx context.Context, filter CatalogFilter) (*CatalogListResult, error)
	GetCatalogSKU(ctx context.Context, skuID string) (*CatalogSKU, error)

	// Orders
	GetLatestOrderForSession(ctx context.Context, ownerSessionHash string) (*Order, *Payment, error)
	CreateOrder(ctx context.Context, ownerSessionHash string, items []OrderItem) (*Order, error)
	UpdateOrderItemsIfUnpaidNoActivePayment(ctx context.Context, orderID, ownerSessionHash string, items []OrderItem) (*Order, error)
	GetOrderByID(ctx context.Context, orderID string) (*Order, error)

	// Payments & Idempotency
	ReservePayment(ctx context.Context, in ReservePaymentInput, creatingLease time.Duration) (*ReservePaymentResult, error)
	AttachStripeIntent(ctx context.Context, paymentID, ownerSessionHash, idempotencyKey, stripeIntentID string, status PaymentStatus) (*Payment, error)
	MarkPaymentFailedAndReleaseIdempotency(ctx context.Context, paymentID, ownerSessionHash, idempotencyKey string, failureCode string) error
	GetPaymentByID(ctx context.Context, paymentID string) (*Payment, error)
	GetPaymentByStripeIntentID(ctx context.Context, stripeIntentID string) (*Payment, error)
	ClaimReconcileCooldown(ctx context.Context, paymentID string, minUpdatedAge, cooldown time.Duration) (bool, error)
	ApplyReconciledState(ctx context.Context, paymentID string, status PaymentStatus, failureCode *string, card CardMetadata, markOrderPaid bool) (*Payment, error)

	// Webhooks
	CommitWebhookEvent(ctx context.Context, in WebhookCommitInput) (applied bool, err error)

	// Admin
	GetAdminOverview(ctx context.Context, filter AdminFilter) (*AdminOverview, error)
	ClearTestData(ctx context.Context) (*ClearTestDataResult, error)
	DeleteTestOrders(ctx context.Context, orderIDs []string) (*ClearTestDataResult, error)
}
