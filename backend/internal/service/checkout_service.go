package service

import (
	"context"
	"errors"
	"strings"

	"github.com/flow-payment-app/backend/internal/domain"
)

// CheckoutService handles catalog browsing and guest checkout session/order lifecycle.
type CheckoutService struct {
	repo domain.Repository
}

// NewCheckoutService creates a CheckoutService.
func NewCheckoutService(repo domain.Repository) *CheckoutService {
	return &CheckoutService{repo: repo}
}

// CheckoutSessionOutput is returned by POST /api/v1/checkout/session.
type CheckoutSessionOutput struct {
	Order               *domain.Order
	ActiveTransactionID *string
	CreatedNew          bool
}

// CheckoutItemRequest is a requested cart line (SKU + quantity).
type CheckoutItemRequest struct {
	SKUID    string
	Quantity int
}

// CheckoutSessionInput is validated input for POST /api/v1/checkout/session.
type CheckoutSessionInput struct {
	SKUID    string
	Items    []CheckoutItemRequest
	StartNew bool
}

func (s *CheckoutService) ListCatalog(ctx context.Context, filter domain.CatalogFilter) (*domain.CatalogListResult, error) {
	return s.repo.ListCatalogSKUs(ctx, filter)
}

// normalizedRequestedItems distinguishes an omitted cart from an explicit (possibly empty) one.
func normalizedRequestedItems(in CheckoutSessionInput) ([]CheckoutItemRequest, bool) {
	if in.Items != nil {
		return in.Items, true
	}
	if skuID := strings.TrimSpace(in.SKUID); skuID != "" {
		return []CheckoutItemRequest{{SKUID: skuID, Quantity: 1}}, true
	}
	return nil, false
}

func (s *CheckoutService) resolveOrderItems(ctx context.Context, reqs []CheckoutItemRequest, hasExplicit bool) ([]domain.OrderItem, error) {
	if !hasExplicit {
		reqs = []CheckoutItemRequest{{SKUID: domain.DefaultSKUID, Quantity: 1}}
	}
	if len(reqs) == 0 {
		return nil, domain.ErrInvalidOrderItems
	}

	order := make([]string, 0, len(reqs))
	quantities := make(map[string]int, len(reqs))
	for _, req := range reqs {
		skuID := strings.TrimSpace(req.SKUID)
		if skuID == "" {
			return nil, domain.ErrInvalidOrderItems
		}
		if req.Quantity < 1 || req.Quantity > domain.MaxItemQuantity {
			return nil, domain.ErrInvalidOrderItems
		}
		if _, seen := quantities[skuID]; !seen {
			order = append(order, skuID)
		}
		quantities[skuID] += req.Quantity
		if quantities[skuID] > domain.MaxItemQuantity {
			return nil, domain.ErrInvalidOrderItems
		}
	}
	if len(order) > domain.MaxOrderItems {
		return nil, domain.ErrInvalidOrderItems
	}

	items := make([]domain.OrderItem, 0, len(order))
	var total int64
	for _, skuID := range order {
		sku, err := s.repo.GetCatalogSKU(ctx, skuID)
		if err != nil {
			return nil, err
		}
		qty := quantities[skuID]
		line := sku.AmountMinor * int64(qty)
		total += line
		if total > domain.MaxAmountMinor {
			return nil, domain.ErrOrderAmountOutOfRange
		}
		items = append(items, domain.OrderItem{
			SKUID:           sku.ID,
			Name:            sku.Name,
			Quantity:        qty,
			UnitAmountMinor: sku.AmountMinor,
			LineAmountMinor: line,
			Currency:        sku.Currency,
		})
	}
	if total < domain.MinAmountMinor || total > domain.MaxAmountMinor {
		return nil, domain.ErrOrderAmountOutOfRange
	}
	return items, nil
}

func sameOrderItems(a, b []domain.OrderItem) bool {
	if len(a) != len(b) {
		return false
	}
	quantities := make(map[string]int, len(a))
	for _, it := range a {
		quantities[it.SKUID] += it.Quantity
	}
	for _, it := range b {
		if quantities[it.SKUID] != it.Quantity {
			return false
		}
	}
	return true
}

func (s *CheckoutService) BootstrapOrUpdateSession(ctx context.Context, ownerSessionHash string, in CheckoutSessionInput) (*CheckoutSessionOutput, error) {
	reqItems, hasExplicit := normalizedRequestedItems(in)

	if in.StartNew {
		items, err := s.resolveOrderItems(ctx, reqItems, hasExplicit)
		if err != nil {
			return nil, err
		}
		order, err := s.repo.CreateOrder(ctx, ownerSessionHash, items)
		if err != nil {
			return nil, err
		}
		return &CheckoutSessionOutput{Order: order, CreatedNew: true}, nil
	}

	order, activePayment, err := s.repo.GetLatestOrderForSession(ctx, ownerSessionHash)
	if errors.Is(err, domain.ErrNotFound) {
		items, resolveErr := s.resolveOrderItems(ctx, reqItems, hasExplicit)
		if resolveErr != nil {
			return nil, resolveErr
		}
		newOrder, createErr := s.repo.CreateOrder(ctx, ownerSessionHash, items)
		if createErr != nil {
			return nil, createErr
		}
		return &CheckoutSessionOutput{Order: newOrder, CreatedNew: true}, nil
	}
	if err != nil {
		return nil, err
	}

	// If the user explicitly requested a cart, apply it only when it differs from the stored order.
	if hasExplicit {
		items, resolveErr := s.resolveOrderItems(ctx, reqItems, true)
		if resolveErr != nil {
			return nil, resolveErr
		}
		if !sameOrderItems(order.Items, items) {
			updated, updErr := s.repo.UpdateOrderItemsIfUnpaidNoActivePayment(ctx, order.ID, ownerSessionHash, items)
			if updErr != nil {
				return nil, updErr
			}
			order = updated
		}
	}

	var activeTxID *string
	if activePayment != nil {
		id := activePayment.ID
		activeTxID = &id
	}
	return &CheckoutSessionOutput{
		Order:               order,
		ActiveTransactionID: activeTxID,
		CreatedNew:          false,
	}, nil
}
