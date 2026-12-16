package domain

import (
	"strconv"
	"time"
)

const (
	CurrencyTHB    = "thb"
	DefaultSKUID   = "sku_demo_thb_19900"
	MinAmountMinor = int64(1000)
	MaxSKUAmount   = int64(19900)
	MaxAmountMinor = int64(99999900)

	MaxOrderItems   = 50
	MaxItemQuantity = 99
)

// OrderStatus represents the lifecycle of an order.
type OrderStatus string

const (
	OrderStatusUnpaid OrderStatus = "unpaid"
	OrderStatusPaid   OrderStatus = "paid"
)

// PaymentStatus represents the canonical 7-state payment state machine.
type PaymentStatus string

const (
	PaymentStatusCreating              PaymentStatus = "creating"
	PaymentStatusRequiresPaymentMethod PaymentStatus = "requires_payment_method"
	PaymentStatusRequiresAction        PaymentStatus = "requires_action"
	PaymentStatusProcessing            PaymentStatus = "processing"
	PaymentStatusSucceeded             PaymentStatus = "succeeded"
	PaymentStatusCanceled              PaymentStatus = "canceled"
	PaymentStatusFailed                PaymentStatus = "failed"
)

// IsPayable returns true when a clientSecret can be re-fetched live from Stripe for browser confirmation.
func (s PaymentStatus) IsPayable() bool {
	return s == PaymentStatusRequiresPaymentMethod || s == PaymentStatusRequiresAction
}

// IsTerminal returns true when no further state transitions are permitted.
func (s PaymentStatus) IsTerminal() bool {
	return s == PaymentStatusSucceeded || s == PaymentStatusCanceled || s == PaymentStatusFailed
}

// IdempotencyStatus tracks HTTP Idempotency-Key execution.
type IdempotencyStatus string

const (
	IdempotencyInProgress IdempotencyStatus = "in_progress"
	IdempotencyCompleted  IdempotencyStatus = "completed"
	IdempotencyFailed     IdempotencyStatus = "failed"
)

// CatalogSKU is a server-owned sample item priced in THB minor units (satang).
type CatalogSKU struct {
	ID          string    `json:"skuId"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	AmountMinor int64     `json:"amountMinor"`
	Currency    string    `json:"currency"`
	IsActive    bool      `json:"-"`
	CreatedAt   time.Time `json:"-"`
}

// CatalogFilter controls search and filtering on catalog_skus.
type CatalogFilter struct {
	Query         string
	Category      string
	MinPriceMinor *int64
	MaxPriceMinor *int64
	Limit         int
	Offset        int
}

// CatalogListResult is returned by catalog listing.
type CatalogListResult struct {
	Items      []CatalogSKU `json:"items"`
	Total      int          `json:"total"`
	Categories []string     `json:"categories"`
}

// OrderItem is a server-priced line item snapshot attached to an order.
type OrderItem struct {
	SKUID           string `json:"skuId"`
	Name            string `json:"name"`
	Quantity        int    `json:"quantity"`
	UnitAmountMinor int64  `json:"unitAmountMinor"`
	LineAmountMinor int64  `json:"lineAmountMinor"`
	Currency        string `json:"currency"`
}

// OrderSummaryName builds a compact item description for legacy single-string surfaces (admin/email/PDF).
func OrderSummaryName(items []OrderItem, fallback string) string {
	if len(items) == 0 {
		return fallback
	}
	if len(items) == 1 {
		if items[0].Quantity > 1 {
			return items[0].Name + " x" + strconv.Itoa(items[0].Quantity)
		}
		return items[0].Name
	}
	return items[0].Name + " +" + strconv.Itoa(len(items)-1) + " more"
}

// Order represents a session-isolated guest checkout order.
type Order struct {
	ID               string      `json:"orderId"`
	OwnerSessionHash string      `json:"-"`
	SKUID            string      `json:"skuId"`
	ItemName         string      `json:"itemName"`
	Description      string      `json:"description,omitempty"`
	Items            []OrderItem `json:"items"`
	AmountMinor      int64       `json:"amountMinor"`
	Currency         string      `json:"currency"`
	Status           OrderStatus `json:"status"`
	CreatedAt        time.Time   `json:"createdAt"`
	UpdatedAt        time.Time   `json:"updatedAt"`
}

// Payment represents a single payment attempt linked to an order (never stores PAN, CVV, or clientSecret).
type Payment struct {
	ID                       string        `json:"transactionId"`
	OrderID                  string        `json:"orderId"`
	OwnerSessionHash         string        `json:"-"`
	StripePaymentIntentID    *string       `json:"-"`
	CardholderName           string        `json:"cardholderName"`
	Email                    string        `json:"email"`
	CardBrand                *string       `json:"cardBrand"`
	CardLast4                *string       `json:"cardLast4"`
	ExpMonth                 *int16        `json:"-"` // Stored internally only; omitted from receipt/admin views per FR-014/FR-019
	ExpYear                  *int16        `json:"-"` // Stored internally only; omitted from receipt/admin views per FR-014/FR-019
	AmountMinor              int64         `json:"amountMinor"`
	Currency                 string        `json:"currency"`
	Status                   PaymentStatus `json:"status"`
	FailureCode              *string       `json:"-"`
	LastStripeEventCreatedAt int64         `json:"-"`
	LastReconciledAt         *time.Time    `json:"-"`
	CreatedAt                time.Time     `json:"createdAt"`
	UpdatedAt                time.Time     `json:"updatedAt"`
}

// IdempotencyRecord binds an Idempotency-Key to a session owner and normalized payload hash.
type IdempotencyRecord struct {
	OwnerSessionHash string
	IdempotencyKey   string
	RequestHash      string
	PaymentID        *string
	Status           IdempotencyStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// WebhookEvent records a verified Stripe event ID for atomic deduplication.
type WebhookEvent struct {
	EventID         string    `json:"eventId"`
	EventType       string    `json:"eventType"`
	PaymentID       *string   `json:"paymentId"`
	StripeCreatedAt int64     `json:"stripeCreatedAt"`
	ProcessedAt     time.Time `json:"processedAt"`
}

// AdminFilter filters admin overview queries.
type AdminFilter struct {
	Status string
	Query  string
	Limit  int
}

// AdminSummary provides aggregate counts and revenue in THB minor units.
type AdminSummary struct {
	TotalOrders       int    `json:"totalOrders"`
	PaidOrders        int    `json:"paidOrders"`
	UnpaidOrders      int    `json:"unpaidOrders"`
	TotalRevenueMinor int64  `json:"totalRevenueMinor"`
	Currency          string `json:"currency"`
	CanClearTestData  bool   `json:"canClearTestData"`
}

// AdminPaymentDTO is an allowlisted admin view of a payment (never includes PAN, CVV, expiry, or clientSecret).
type AdminPaymentDTO struct {
	TransactionID  string        `json:"transactionId"`
	OrderID        string        `json:"orderId"`
	Status         PaymentStatus `json:"status"`
	AmountMinor    int64         `json:"amountMinor"`
	Currency       string        `json:"currency"`
	CardholderName string        `json:"cardholderName"`
	Email          string        `json:"email"`
	CardBrand      *string       `json:"cardBrand"`
	CardLast4      *string       `json:"cardLast4"`
	FailureCode    *string       `json:"failureCode"`
	FailureMessage *string       `json:"failureMessage"`
	CreatedAt      time.Time     `json:"createdAt"`
	UpdatedAt      time.Time     `json:"updatedAt"`
}

// AdminOverview is returned by GET /api/v1/admin/overview.
type AdminOverview struct {
	Summary       AdminSummary      `json:"summary"`
	Orders        []Order           `json:"orders"`
	Payments      []AdminPaymentDTO `json:"payments"`
	WebhookEvents []WebhookEvent    `json:"webhookEvents"`
}

// ClearTestDataResult reports deleted row counts from POST /api/v1/admin/clear-test-data.
type ClearTestDataResult struct {
	Orders          int64 `json:"orders"`
	Payments        int64 `json:"payments"`
	IdempotencyKeys int64 `json:"idempotencyKeys"`
	WebhookEvents   int64 `json:"webhookEvents"`
}

// SafeFailureMessage maps allowlisted Stripe/internal failure codes to user-friendly messages.
// Never exposes raw gateway errors.
func SafeFailureMessage(code *string) *string {
	if code == nil || *code == "" {
		return nil
	}
	var msg string
	switch *code {
	case "card_declined":
		msg = "Your card was declined. Please check your card details or try another card."
	case "insufficient_funds":
		msg = "Your card has insufficient funds. Please try another card."
	case "expired_card":
		msg = "This card has expired. Please use another card."
	case "incorrect_cvc":
		msg = "The card security code (CVV) is incorrect. Please check and try again."
	case "authentication_required", "3ds_canceled":
		msg = "Card authentication was not completed. Please try again or use another card."
	default:
		msg = "Payment could not be completed. Please try again with another card."
	}
	return &msg
}

// NormalizeFailureCode maps an arbitrary gateway error code into the allowlisted failure_code vocabulary.
func NormalizeFailureCode(raw string) string {
	switch raw {
	case "card_declined", "insufficient_funds", "expired_card", "incorrect_cvc",
		"authentication_required", "3ds_canceled", "processing_error":
		return raw
	default:
		return "processing_error"
	}
}
