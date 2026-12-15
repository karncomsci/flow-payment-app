package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/flow-payment-app/backend/internal/domain"
)

const ClearTestDataConfirmToken = "CLEAR_TEST_DATA"
const DeleteTestOrdersConfirmToken = "DELETE_TEST_ORDERS"

var (
	ErrClearTestDataForbidden = errors.New("clearing test data is forbidden in production or live mode")
	ErrInvalidClearConfirm    = errors.New("invalid confirmation token")
	ErrInvalidTestOrderIDs    = errors.New("invalid test order IDs")
	testOrderIDPattern        = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// AdminService handles admin inspection and fail-closed test-data reset.
type AdminService struct {
	repo             domain.Repository
	canClearTestData bool
}

// NewAdminService constructs an AdminService.
func NewAdminService(repo domain.Repository, canClearTestData bool) *AdminService {
	return &AdminService{
		repo:             repo,
		canClearTestData: canClearTestData,
	}
}

func (s *AdminService) CanClearTestData() bool {
	return s.canClearTestData
}

func (s *AdminService) GetOverview(ctx context.Context, filter domain.AdminFilter) (*domain.AdminOverview, error) {
	overview, err := s.repo.GetAdminOverview(ctx, filter)
	if err != nil {
		return nil, err
	}
	overview.Summary.CanClearTestData = s.canClearTestData
	return overview, nil
}

func (s *AdminService) ClearTestData(ctx context.Context, confirmToken string) (*domain.ClearTestDataResult, error) {
	if !s.canClearTestData {
		return nil, ErrClearTestDataForbidden
	}
	if confirmToken != ClearTestDataConfirmToken {
		return nil, ErrInvalidClearConfirm
	}
	return s.repo.ClearTestData(ctx)
}

func (s *AdminService) DeleteTestOrders(ctx context.Context, confirmToken string, orderIDs []string) (*domain.ClearTestDataResult, error) {
	if !s.canClearTestData {
		return nil, ErrClearTestDataForbidden
	}
	if confirmToken != DeleteTestOrdersConfirmToken {
		return nil, ErrInvalidClearConfirm
	}
	if len(orderIDs) == 0 || len(orderIDs) > 100 {
		return nil, ErrInvalidTestOrderIDs
	}
	unique := make(map[string]struct{}, len(orderIDs))
	ids := make([]string, 0, len(orderIDs))
	for _, id := range orderIDs {
		if !testOrderIDPattern.MatchString(id) {
			return nil, ErrInvalidTestOrderIDs
		}
		id = strings.ToLower(id)
		if _, exists := unique[id]; exists {
			return nil, ErrInvalidTestOrderIDs
		}
		unique[id] = struct{}{}
		ids = append(ids, id)
	}
	return s.repo.DeleteTestOrders(ctx, ids)
}
