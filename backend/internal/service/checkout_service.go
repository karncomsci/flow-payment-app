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

func (s *CheckoutService) ListCatalog(ctx context.Context, filter domain.CatalogFilter) (*domain.CatalogListResult, error) {
	return s.repo.ListCatalogSKUs(ctx, filter)
}

func (s *CheckoutService) BootstrapOrUpdateSession(ctx context.Context, ownerSessionHash, requestedSKUID string, startNew bool) (*CheckoutSessionOutput, error) {
	skuID := strings.TrimSpace(requestedSKUID)
	if skuID == "" {
		skuID = domain.DefaultSKUID
	}

	if startNew {
		sku, err := s.repo.GetCatalogSKU(ctx, skuID)
		if err != nil {
			return nil, err
		}
		order, err := s.repo.CreateOrder(ctx, ownerSessionHash, sku)
		if err != nil {
			return nil, err
		}
		return &CheckoutSessionOutput{Order: order, CreatedNew: true}, nil
	}

	order, activePayment, err := s.repo.GetLatestOrderForSession(ctx, ownerSessionHash)
	if errors.Is(err, domain.ErrNotFound) {
		sku, skuErr := s.repo.GetCatalogSKU(ctx, skuID)
		if skuErr != nil {
			return nil, skuErr
		}
		newOrder, createErr := s.repo.CreateOrder(ctx, ownerSessionHash, sku)
		if createErr != nil {
			return nil, createErr
		}
		return &CheckoutSessionOutput{Order: newOrder, CreatedNew: true}, nil
	}
	if err != nil {
		return nil, err
	}

	// If the user explicitly requested a different SKU on an existing order:
	if strings.TrimSpace(requestedSKUID) != "" && requestedSKUID != order.SKUID {
		sku, skuErr := s.repo.GetCatalogSKU(ctx, skuID)
		if skuErr != nil {
			return nil, skuErr
		}
		updated, updErr := s.repo.UpdateOrderSKUIfUnpaidNoActivePayment(ctx, order.ID, ownerSessionHash, sku)
		if updErr != nil {
			return nil, updErr
		}
		return &CheckoutSessionOutput{Order: updated, CreatedNew: false}, nil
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
