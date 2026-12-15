package service

import (
	"context"
	"errors"

	"github.com/flow-payment-app/backend/internal/domain"
)

const ClearTestDataConfirmToken = "CLEAR_TEST_DATA"

var (
	ErrClearTestDataForbidden = errors.New("clearing test data is forbidden in production or live mode")
	ErrInvalidClearConfirm    = errors.New("invalid confirmation token")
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
