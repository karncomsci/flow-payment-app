package repository_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/flow-payment-app/backend/internal/db"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/repository"
)

func openTestRepo(t *testing.T) *repository.PostgresRepository {
	t.Helper()
	testURL := os.Getenv("TEST_DATABASE_URL")
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, testURL)
	if err != nil {
		t.Fatalf("connect TEST_DATABASE_URL: %v", err)
	}
	t.Cleanup(pool.Close)
	return repository.NewPostgresRepository(pool)
}

func orderItemsForSKU(sku *domain.CatalogSKU) []domain.OrderItem {
	return []domain.OrderItem{{
		SKUID:           sku.ID,
		Name:            sku.Name,
		Quantity:        1,
		UnitAmountMinor: sku.AmountMinor,
		LineAmountMinor: sku.AmountMinor,
		Currency:        sku.Currency,
	}}
}

func TestPostgres_MultiItemOrderPersistence(t *testing.T) {
	repo := openTestRepo(t)
	ctx := context.Background()

	vouchers, err := repo.ListCatalogSKUs(ctx, domain.CatalogFilter{Category: "Vouchers", Limit: 50})
	if err != nil || len(vouchers.Items) < 2 {
		t.Fatalf("ListCatalogSKUs(Vouchers): items=%d err=%v", len(vouchers.Items), err)
	}
	first := &vouchers.Items[0]
	second := &vouchers.Items[1]

	items := []domain.OrderItem{
		{
			SKUID: first.ID, Name: first.Name, Quantity: 2,
			UnitAmountMinor: first.AmountMinor, LineAmountMinor: first.AmountMinor * 2, Currency: first.Currency,
		},
		{
			SKUID: second.ID, Name: second.Name, Quantity: 1,
			UnitAmountMinor: second.AmountMinor, LineAmountMinor: second.AmountMinor, Currency: second.Currency,
		},
	}
	wantTotal := first.AmountMinor*2 + second.AmountMinor
	ownerHash := "integ_multi_" + time.Now().Format("20060102150405.000000")

	order, err := repo.CreateOrder(ctx, ownerHash, items)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if order.AmountMinor != wantTotal || len(order.Items) != 2 {
		t.Fatalf("created order mismatch: amount=%d items=%+v", order.AmountMinor, order.Items)
	}

	loaded, err := repo.GetOrderByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("GetOrderByID: %v", err)
	}
	if loaded.AmountMinor != wantTotal || len(loaded.Items) != 2 {
		t.Fatalf("loaded order mismatch: amount=%d items=%+v", loaded.AmountMinor, loaded.Items)
	}
	if loaded.Items[0].SKUID != first.ID || loaded.Items[0].Quantity != 2 || loaded.Items[0].LineAmountMinor != first.AmountMinor*2 {
		t.Fatalf("first line mismatch: %+v", loaded.Items[0])
	}
	if loaded.Items[1].SKUID != second.ID || loaded.Items[1].Quantity != 1 || loaded.Items[1].LineAmountMinor != second.AmountMinor {
		t.Fatalf("second line mismatch: %+v", loaded.Items[1])
	}

	overview, err := repo.GetAdminOverview(ctx, domain.AdminFilter{Query: order.ID, Limit: 10})
	if err != nil {
		t.Fatalf("GetAdminOverview: %v", err)
	}
	if len(overview.Orders) != 1 || len(overview.Orders[0].Items) != 2 || overview.Orders[0].AmountMinor != wantTotal {
		t.Fatalf("admin overview order mismatch: orders=%+v", overview.Orders)
	}

	updatedItems := []domain.OrderItem{
		{
			SKUID: first.ID, Name: first.Name, Quantity: 3,
			UnitAmountMinor: first.AmountMinor, LineAmountMinor: first.AmountMinor * 3, Currency: first.Currency,
		},
	}
	wantUpdatedTotal := first.AmountMinor * 3
	updated, err := repo.UpdateOrderItemsIfUnpaidNoActivePayment(ctx, order.ID, ownerHash, updatedItems)
	if err != nil {
		t.Fatalf("UpdateOrderItemsIfUnpaidNoActivePayment: %v", err)
	}
	if updated.AmountMinor != wantUpdatedTotal || len(updated.Items) != 1 || updated.Items[0].Quantity != 3 {
		t.Fatalf("updated order mismatch: amount=%d items=%+v", updated.AmountMinor, updated.Items)
	}

	loadedAgain, err := repo.GetOrderByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("GetOrderByID after update: %v", err)
	}
	if loadedAgain.AmountMinor != wantUpdatedTotal || len(loadedAgain.Items) != 1 || loadedAgain.Items[0].Quantity != 3 {
		t.Fatalf("reloaded updated order mismatch: amount=%d items=%+v", loadedAgain.AmountMinor, loadedAgain.Items)
	}
}

func TestPostgres_ConcurrentReserveAndWebhookAtomicity(t *testing.T) {
	repo := openTestRepo(t)
	ctx := context.Background()

	// Verify seeded catalog >= 100 SKUs
	catalog, err := repo.ListCatalogSKUs(ctx, domain.CatalogFilter{Limit: 200})
	if err != nil {
		t.Fatalf("ListCatalogSKUs: %v", err)
	}
	if catalog.Total < 100 {
		t.Fatalf("expected >= 100 seeded SKUs, got %d", catalog.Total)
	}

	sku, err := repo.GetCatalogSKU(ctx, domain.DefaultSKUID)
	if err != nil {
		t.Fatalf("GetCatalogSKU: %v", err)
	}

	ownerHash := "integ_owner_" + time.Now().Format("20060102150405.000000")
	order, err := repo.CreateOrder(ctx, ownerHash, orderItemsForSKU(sku))
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}

	// Concurrent ReservePayment with distinct Idempotency-Keys: at most 1 creates a new payment.
	const workers = 5
	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		createdCnt  int
		conflictCnt int
		createdID   string
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := repo.ReservePayment(ctx, domain.ReservePaymentInput{
				OrderID:          order.ID,
				OwnerSessionHash: ownerHash,
				IdempotencyKey:   "idem_conc_" + order.ID[:8] + "_" + string(rune('a'+idx)),
				RequestHash:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
				CardholderName:   "สมชาย ใจดี",
				Email:            "somchai@example.com",
			}, 20*time.Second)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if errors.Is(err, domain.ErrPaymentInProgress) {
					conflictCnt++
				} else {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if res.CreatedNew {
				createdCnt++
				createdID = res.Payment.ID
			}
		}(i)
	}
	wg.Wait()

	if createdCnt != 1 {
		t.Fatalf("expected exactly 1 newly reserved payment, got created=%d conflicts=%d", createdCnt, conflictCnt)
	}

	// Idempotency key reused with different payload hash -> ErrIdempotencyMismatch
	_, err = repo.ReservePayment(ctx, domain.ReservePaymentInput{
		OrderID:          order.ID,
		OwnerSessionHash: ownerHash,
		IdempotencyKey:   "idem_conc_" + order.ID[:8] + "_a",
		RequestHash:      "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
		CardholderName:   "Other Name",
		Email:            "other@example.com",
	}, 20*time.Second)
	if !errors.Is(err, domain.ErrIdempotencyMismatch) && !errors.Is(err, domain.ErrPaymentInProgress) {
		t.Fatalf("expected ErrIdempotencyMismatch or ErrPaymentInProgress, got %v", err)
	}

	// Attach intent and commit atomic webhook
	piID := "pi_integ_" + createdID[:8]
	if _, err := repo.AttachStripeIntent(ctx, createdID, ownerHash, "", piID, domain.PaymentStatusRequiresPaymentMethod); err != nil {
		t.Fatalf("AttachStripeIntent: %v", err)
	}

	brand := "visa"
	last4 := "4242"
	applied, err := repo.CommitWebhookEvent(ctx, domain.WebhookCommitInput{
		EventID:         "evt_integ_" + createdID[:8],
		EventType:       "payment_intent.succeeded",
		PaymentID:       createdID,
		StripeIntentID:  piID,
		StripeCreatedAt: 200,
		NewStatus:       domain.PaymentStatusSucceeded,
		Card:            domain.CardMetadata{Brand: &brand, Last4: &last4},
		MarkOrderPaid:   true,
	})
	if err != nil || !applied {
		t.Fatalf("CommitWebhookEvent failed: applied=%v err=%v", applied, err)
	}

	// Duplicate event_id is safely deduplicated
	dupApplied, err := repo.CommitWebhookEvent(ctx, domain.WebhookCommitInput{
		EventID:         "evt_integ_" + createdID[:8],
		EventType:       "payment_intent.succeeded",
		PaymentID:       createdID,
		StripeIntentID:  piID,
		StripeCreatedAt: 200,
		NewStatus:       domain.PaymentStatusSucceeded,
		MarkOrderPaid:   true,
	})
	if err != nil || dupApplied {
		t.Fatalf("expected duplicate event_id to return applied=false, got applied=%v err=%v", dupApplied, err)
	}

	// Order is marked paid
	paidOrder, err := repo.GetOrderByID(ctx, order.ID)
	if err != nil || paidOrder.Status != domain.OrderStatusPaid {
		t.Fatalf("expected order status=paid, got %+v err=%v", paidOrder, err)
	}

	active, err := repo.CreateOrder(ctx, ownerHash, orderItemsForSKU(sku))
	if err != nil {
		t.Fatalf("CreateOrder for active payment: %v", err)
	}
	if _, err := repo.ReservePayment(ctx, domain.ReservePaymentInput{
		OrderID:          active.ID,
		OwnerSessionHash: ownerHash,
		IdempotencyKey:   "idem_active_" + active.ID,
		RequestHash:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CardholderName:   "Test Checkout",
		Email:            "test@example.com",
	}, 20*time.Second); err != nil {
		t.Fatalf("ReservePayment for active order: %v", err)
	}
	if _, err := repo.DeleteTestOrders(ctx, []string{order.ID, active.ID}); !errors.Is(err, domain.ErrPaymentInProgress) {
		t.Fatalf("expected open payment to block the whole deletion, got %v", err)
	}
	if _, err := repo.GetOrderByID(ctx, order.ID); err != nil {
		t.Fatalf("blocked deletion changed another order: %v", err)
	}
	deleted, err := repo.DeleteTestOrders(ctx, []string{order.ID})
	if err != nil || deleted.Orders != 1 || deleted.Payments != 1 || deleted.IdempotencyKeys != 1 || deleted.WebhookEvents != 1 {
		t.Fatalf("selected deletion: counts=%+v err=%v", deleted, err)
	}
	if _, err := repo.GetOrderByID(ctx, order.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected selected order to be gone, got %v", err)
	}
	if _, err := repo.GetOrderByID(ctx, active.ID); err != nil {
		t.Fatalf("unselected order was changed: %v", err)
	}

	// Admin ClearTestData deletes transactional rows but preserves >= 100 catalog SKUs
	if _, err := repo.ClearTestData(ctx); err != nil {
		t.Fatalf("ClearTestData: %v", err)
	}
	afterCatalog, err := repo.ListCatalogSKUs(ctx, domain.CatalogFilter{Limit: 10})
	if err != nil || afterCatalog.Total < 100 {
		t.Fatalf("expected catalog_skus preserved after ClearTestData, got total=%d err=%v", afterCatalog.Total, err)
	}
}
