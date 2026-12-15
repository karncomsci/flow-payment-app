package service

import (
	"context"
	"errors"
	"testing"

	"github.com/flow-payment-app/backend/internal/domain"
)

func TestAdminService_FailClosedClearTestData(t *testing.T) {
	repo := &fakeRepo{}

	// Production / live mode: fail-closed block
	prodSvc := NewAdminService(repo, false)
	if prodSvc.CanClearTestData() {
		t.Fatal("expected CanClearTestData=false in production")
	}
	if _, err := prodSvc.ClearTestData(context.Background(), ClearTestDataConfirmToken); !errors.Is(err, ErrClearTestDataForbidden) {
		t.Fatalf("expected ErrClearTestDataForbidden, got %v", err)
	}

	// Test mode: wrong confirmation token rejected
	testSvc := NewAdminService(repo, true)
	if _, err := testSvc.ClearTestData(context.Background(), "WRONG"); !errors.Is(err, ErrInvalidClearConfirm) {
		t.Fatalf("expected ErrInvalidClearConfirm, got %v", err)
	}

	// Test mode: exact confirmation token succeeds
	res, err := testSvc.ClearTestData(context.Background(), ClearTestDataConfirmToken)
	if err != nil {
		t.Fatalf("expected ClearTestData to succeed, got %v", err)
	}
	if res.Orders != 1 || res.Payments != 1 {
		t.Fatalf("unexpected cleared counts: %+v", res)
	}

	overview, err := testSvc.GetOverview(context.Background(), domain.AdminFilter{Limit: 20})
	if err != nil {
		t.Fatalf("GetOverview failed: %v", err)
	}
	if !overview.Summary.CanClearTestData {
		t.Fatal("expected summary.canClearTestData=true")
	}
}

func TestAdminService_RejectsInvalidTestOrderSelection(t *testing.T) {
	svc := NewAdminService(&fakeRepo{}, true)
	const id = "00000000-0000-4000-8000-000000000001"
	if _, err := svc.DeleteTestOrders(context.Background(), ClearTestDataConfirmToken, []string{id}); !errors.Is(err, ErrInvalidClearConfirm) {
		t.Fatalf("expected the selected-orders confirmation token, got %v", err)
	}
	for _, ids := range [][]string{nil, {"invalid"}, {id, id}} {
		if _, err := svc.DeleteTestOrders(context.Background(), DeleteTestOrdersConfirmToken, ids); !errors.Is(err, ErrInvalidTestOrderIDs) {
			t.Errorf("expected invalid test order IDs for %v, got %v", ids, err)
		}
	}
}
