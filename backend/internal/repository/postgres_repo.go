package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/db"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository implements domain.Repository using pgx/v5.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository creates a PostgresRepository backed by a pgxpool.Pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Ping(ctx context.Context) error {
	return db.PingWithTimeout(ctx, r.pool, 4*time.Second)
}

func (r *PostgresRepository) ListCatalogSKUs(ctx context.Context, filter domain.CatalogFilter) (*domain.CatalogListResult, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	where := []string{"is_active = TRUE"}
	args := []any{}
	idx := 1

	if q := strings.TrimSpace(filter.Query); q != "" {
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR description ILIKE $%d OR id ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}
	if cat := strings.TrimSpace(filter.Category); cat != "" {
		where = append(where, fmt.Sprintf("category = $%d", idx))
		args = append(args, cat)
		idx++
	}
	if filter.MinPriceMinor != nil {
		where = append(where, fmt.Sprintf("amount_minor >= $%d", idx))
		args = append(args, *filter.MinPriceMinor)
		idx++
	}
	if filter.MaxPriceMinor != nil {
		where = append(where, fmt.Sprintf("amount_minor <= $%d", idx))
		args = append(args, *filter.MaxPriceMinor)
		idx++
	}

	whereClause := strings.Join(where, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM catalog_skus WHERE " + whereClause
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count catalog_skus: %w", err)
	}

	listSQL := fmt.Sprintf(`
		SELECT id, name, category, description, amount_minor, currency, is_active, created_at
		FROM catalog_skus
		WHERE %s
		ORDER BY CASE WHEN id = 'sku_demo_thb_19900' THEN 0 ELSE 1 END, amount_minor ASC, id ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, idx, idx+1)

	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("query catalog_skus: %w", err)
	}
	defer rows.Close()

	items := make([]domain.CatalogSKU, 0)
	for rows.Next() {
		var sku domain.CatalogSKU
		if err := rows.Scan(&sku.ID, &sku.Name, &sku.Category, &sku.Description, &sku.AmountMinor, &sku.Currency, &sku.IsActive, &sku.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan catalog_sku: %w", err)
		}
		items = append(items, sku)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate catalog_skus: %w", err)
	}

	catRows, err := r.pool.Query(ctx, `SELECT DISTINCT category FROM catalog_skus WHERE is_active = TRUE ORDER BY category ASC`)
	if err != nil {
		return nil, fmt.Errorf("query catalog categories: %w", err)
	}
	defer catRows.Close()

	categories := make([]string, 0)
	for catRows.Next() {
		var cat string
		if err := catRows.Scan(&cat); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		categories = append(categories, cat)
	}
	if err := catRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate categories: %w", err)
	}

	return &domain.CatalogListResult{
		Items:      items,
		Total:      total,
		Categories: categories,
	}, nil
}

func (r *PostgresRepository) GetCatalogSKU(ctx context.Context, skuID string) (*domain.CatalogSKU, error) {
	var sku domain.CatalogSKU
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, category, description, amount_minor, currency, is_active, created_at
		FROM catalog_skus
		WHERE id = $1 AND is_active = TRUE
	`, skuID).Scan(&sku.ID, &sku.Name, &sku.Category, &sku.Description, &sku.AmountMinor, &sku.Currency, &sku.IsActive, &sku.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get catalog_sku: %w", err)
	}
	return &sku, nil
}

func (r *PostgresRepository) GetLatestOrderForSession(ctx context.Context, ownerSessionHash string) (*domain.Order, *domain.Payment, error) {
	var o domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.owner_session_hash, o.sku_id, o.item_name, c.description, o.amount_minor, o.currency, o.status, o.created_at, o.updated_at
		FROM orders o
		JOIN catalog_skus c ON c.id = o.sku_id
		WHERE o.owner_session_hash = $1
		ORDER BY o.created_at DESC
		LIMIT 1
	`, ownerSessionHash).Scan(
		&o.ID, &o.OwnerSessionHash, &o.SKUID, &o.ItemName, &o.Description,
		&o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get latest order: %w", err)
	}
	items, err := loadOrderItems(ctx, r.pool, o.ID)
	if err != nil {
		return nil, nil, err
	}
	o.Items = items

	var p domain.Payment
	pErr := r.pool.QueryRow(ctx, `
		SELECT id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		       card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		       failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
		FROM payments
		WHERE order_id = $1 AND status NOT IN ('canceled', 'failed')
		ORDER BY created_at DESC
		LIMIT 1
	`, o.ID).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(pErr, pgx.ErrNoRows) {
		return &o, nil, nil
	}
	if pErr != nil {
		return nil, nil, fmt.Errorf("get active payment for order: %w", pErr)
	}
	return &o, &p, nil
}

type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadOrderItems(ctx context.Context, q rowsQuerier, orderID string) ([]domain.OrderItem, error) {
	rows, err := q.Query(ctx, `
		SELECT sku_id, item_name, quantity, unit_amount_minor, line_amount_minor, currency
		FROM order_items
		WHERE order_id = $1
		ORDER BY id ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.OrderItem, 0)
	for rows.Next() {
		var it domain.OrderItem
		if err := rows.Scan(&it.SKUID, &it.Name, &it.Quantity, &it.UnitAmountMinor, &it.LineAmountMinor, &it.Currency); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate order items: %w", err)
	}
	return items, nil
}

func summarizeOrderItems(items []domain.OrderItem) (skuID, itemName string, amountMinor int64, currency string) {
	first := items[0]
	for _, it := range items {
		amountMinor += it.LineAmountMinor
	}
	currency = first.Currency
	if currency == "" {
		currency = domain.CurrencyTHB
	}
	return first.SKUID, domain.OrderSummaryName(items, first.Name), amountMinor, currency
}

func insertOrderItems(ctx context.Context, tx pgx.Tx, orderID string, items []domain.OrderItem) error {
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items (order_id, sku_id, item_name, quantity, unit_amount_minor, line_amount_minor, currency)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, orderID, it.SKUID, it.Name, it.Quantity, it.UnitAmountMinor, it.LineAmountMinor, it.Currency); err != nil {
			return fmt.Errorf("insert order item: %w", err)
		}
	}
	return nil
}

func (r *PostgresRepository) CreateOrder(ctx context.Context, ownerSessionHash string, items []domain.OrderItem) (*domain.Order, error) {
	if len(items) == 0 {
		return nil, domain.ErrInvalidOrderItems
	}
	skuID, itemName, amountMinor, currency := summarizeOrderItems(items)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create order tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var o domain.Order
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (owner_session_hash, sku_id, item_name, amount_minor, currency, status)
		VALUES ($1, $2, $3, $4, $5, 'unpaid')
		RETURNING id, owner_session_hash, sku_id, item_name, amount_minor, currency, status, created_at, updated_at
	`, ownerSessionHash, skuID, itemName, amountMinor, currency).Scan(
		&o.ID, &o.OwnerSessionHash, &o.SKUID, &o.ItemName,
		&o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}
	if err := insertOrderItems(ctx, tx, o.ID, items); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT description FROM catalog_skus WHERE id = $1`, skuID).Scan(&o.Description); err != nil {
		return nil, fmt.Errorf("load first item description: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create order tx: %w", err)
	}
	o.Items = items
	return &o, nil
}

func (r *PostgresRepository) UpdateOrderItemsIfUnpaidNoActivePayment(ctx context.Context, orderID, ownerSessionHash string, items []domain.OrderItem) (*domain.Order, error) {
	if len(items) == 0 {
		return nil, domain.ErrInvalidOrderItems
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status domain.OrderStatus
	var owner string
	err = tx.QueryRow(ctx, `SELECT owner_session_hash, status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&owner, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock order: %w", err)
	}
	if owner != ownerSessionHash {
		return nil, domain.ErrForbidden
	}
	if status == domain.OrderStatusPaid {
		return nil, domain.ErrOrderAlreadyPaid
	}

	var hasActive bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM payments WHERE order_id = $1 AND status NOT IN ('canceled', 'failed'))
	`, orderID).Scan(&hasActive); err != nil {
		return nil, fmt.Errorf("check active payment: %w", err)
	}
	if hasActive {
		return nil, domain.ErrOrderHasActivePayment
	}

	skuID, itemName, amountMinor, currency := summarizeOrderItems(items)
	if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE order_id = $1`, orderID); err != nil {
		return nil, fmt.Errorf("delete order items: %w", err)
	}

	var o domain.Order
	err = tx.QueryRow(ctx, `
		UPDATE orders
		SET sku_id = $2, item_name = $3, amount_minor = $4, currency = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING id, owner_session_hash, sku_id, item_name, amount_minor, currency, status, created_at, updated_at
	`, orderID, skuID, itemName, amountMinor, currency).Scan(
		&o.ID, &o.OwnerSessionHash, &o.SKUID, &o.ItemName,
		&o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update order items: %w", err)
	}
	if err := insertOrderItems(ctx, tx, orderID, items); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT description FROM catalog_skus WHERE id = $1`, skuID).Scan(&o.Description); err != nil {
		return nil, fmt.Errorf("load first item description: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit order update: %w", err)
	}
	o.Items = items
	return &o, nil
}

func (r *PostgresRepository) GetOrderByID(ctx context.Context, orderID string) (*domain.Order, error) {
	var o domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.owner_session_hash, o.sku_id, o.item_name, c.description, o.amount_minor, o.currency, o.status, o.created_at, o.updated_at
		FROM orders o
		JOIN catalog_skus c ON c.id = o.sku_id
		WHERE o.id = $1
	`, orderID).Scan(
		&o.ID, &o.OwnerSessionHash, &o.SKUID, &o.ItemName, &o.Description,
		&o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get order by id: %w", err)
	}
	items, err := loadOrderItems(ctx, r.pool, o.ID)
	if err != nil {
		return nil, err
	}
	o.Items = items
	return &o, nil
}

func (r *PostgresRepository) ReservePayment(ctx context.Context, in domain.ReservePaymentInput, creatingLease time.Duration) (*domain.ReservePaymentResult, error) {
	if creatingLease <= 0 {
		creatingLease = 20 * time.Second
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin reserve tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Lock the parent order row to serialize concurrent payment creation attempts.
	var o domain.Order
	err = tx.QueryRow(ctx, `
		SELECT id, owner_session_hash, sku_id, item_name, amount_minor, currency, status, created_at, updated_at
		FROM orders
		WHERE id = $1
		FOR UPDATE
	`, in.OrderID).Scan(
		&o.ID, &o.OwnerSessionHash, &o.SKUID, &o.ItemName,
		&o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock order for reservation: %w", err)
	}
	if o.OwnerSessionHash != in.OwnerSessionHash {
		return nil, domain.ErrForbidden
	}
	if o.Status == domain.OrderStatusPaid {
		return nil, domain.ErrOrderAlreadyPaid
	}

	// 2. Check Idempotency-Key binding for this owner session.
	var idem domain.IdempotencyRecord
	idemErr := tx.QueryRow(ctx, `
		SELECT owner_session_hash, idempotency_key, request_hash, payment_id, status, created_at, updated_at
		FROM idempotency_keys
		WHERE owner_session_hash = $1 AND idempotency_key = $2
		FOR UPDATE
	`, in.OwnerSessionHash, in.IdempotencyKey).Scan(
		&idem.OwnerSessionHash, &idem.IdempotencyKey, &idem.RequestHash,
		&idem.PaymentID, &idem.Status, &idem.CreatedAt, &idem.UpdatedAt,
	)
	if idemErr != nil && !errors.Is(idemErr, pgx.ErrNoRows) {
		return nil, fmt.Errorf("query idempotency key: %w", idemErr)
	}
	if idemErr == nil {
		if idem.RequestHash != in.RequestHash {
			return nil, domain.ErrIdempotencyMismatch
		}
		if idem.PaymentID != nil {
			p, err := scanPaymentByID(ctx, tx, *idem.PaymentID)
			if err != nil {
				return nil, err
			}
			if p.Status == domain.PaymentStatusCreating {
				if time.Since(p.UpdatedAt) < creatingLease {
					return nil, domain.ErrPaymentInProgress
				}
				// Atomically claim the stale lease by bumping updated_at so concurrent callers see ErrPaymentInProgress.
				if _, err := tx.Exec(ctx, `UPDATE payments SET updated_at = NOW() WHERE id = $1 AND status = 'creating'`, p.ID); err != nil {
					return nil, fmt.Errorf("claim stale creating lease: %w", err)
				}
				if err := tx.Commit(ctx); err != nil {
					return nil, fmt.Errorf("commit stale lease claim: %w", err)
				}
				return &domain.ReservePaymentResult{
					Order:              &o,
					Payment:            p,
					StaleCreatingLease: true,
				}, nil
			}
			if err := tx.Commit(ctx); err != nil {
				return nil, fmt.Errorf("commit idempotent replay: %w", err)
			}
			return &domain.ReservePaymentResult{
				Order:            &o,
				Payment:          p,
				IdempotentReplay: true,
			}, nil
		}
		if idem.Status == domain.IdempotencyInProgress {
			return nil, domain.ErrIdempotencyInFlight
		}
	}

	// 3. Check if an active or succeeded payment already exists for this order.
	existing, existErr := scanActivePaymentForOrder(ctx, tx, o.ID)
	if existErr != nil && !errors.Is(existErr, pgx.ErrNoRows) {
		return nil, fmt.Errorf("query active payment: %w", existErr)
	}
	if existErr == nil {
		if existing.Status == domain.PaymentStatusSucceeded {
			return nil, domain.ErrOrderAlreadyPaid
		}
		if existing.Status == domain.PaymentStatusCreating {
			if time.Since(existing.UpdatedAt) < creatingLease {
				return nil, domain.ErrPaymentInProgress
			}
			if _, err := tx.Exec(ctx, `UPDATE payments SET updated_at = NOW() WHERE id = $1 AND status = 'creating'`, existing.ID); err != nil {
				return nil, fmt.Errorf("claim stale creating lease: %w", err)
			}
			if err := tx.Commit(ctx); err != nil {
				return nil, fmt.Errorf("commit stale creating claim: %w", err)
			}
			return &domain.ReservePaymentResult{
				Order:              &o,
				Payment:            existing,
				StaleCreatingLease: true,
			}, nil
		}
		// Record idempotency key pointing to the existing active payment so replays remain consistent.
		if errors.Is(idemErr, pgx.ErrNoRows) {
			if _, err := tx.Exec(ctx, `
				INSERT INTO idempotency_keys (owner_session_hash, idempotency_key, request_hash, payment_id, status)
				VALUES ($1, $2, $3, $4, 'completed')
			`, in.OwnerSessionHash, in.IdempotencyKey, in.RequestHash, existing.ID); err != nil {
				return nil, fmt.Errorf("insert idempotency for existing payment: %w", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit reuse active payment: %w", err)
		}
		return &domain.ReservePaymentResult{
			Order:          &o,
			Payment:        existing,
			ReusedExisting: true,
		}, nil
	}

	// 4. Reserve a brand new 'creating' payment row (partial unique index enforces DB-level uniqueness).
	var p domain.Payment
	err = tx.QueryRow(ctx, `
		INSERT INTO payments (order_id, owner_session_hash, cardholder_name, email, amount_minor, currency, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'creating')
		RETURNING id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		          card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		          failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
	`, o.ID, in.OwnerSessionHash, in.CardholderName, in.Email, o.AmountMinor, o.Currency).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrPaymentInProgress
		}
		return nil, fmt.Errorf("insert creating payment: %w", err)
	}

	if errors.Is(idemErr, pgx.ErrNoRows) {
		if _, err := tx.Exec(ctx, `
			INSERT INTO idempotency_keys (owner_session_hash, idempotency_key, request_hash, payment_id, status)
			VALUES ($1, $2, $3, $4, 'in_progress')
		`, in.OwnerSessionHash, in.IdempotencyKey, in.RequestHash, p.ID); err != nil {
			return nil, fmt.Errorf("insert idempotency key: %w", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE idempotency_keys
			SET payment_id = $3, status = 'in_progress', updated_at = NOW()
			WHERE owner_session_hash = $1 AND idempotency_key = $2
		`, in.OwnerSessionHash, in.IdempotencyKey, p.ID); err != nil {
			return nil, fmt.Errorf("update idempotency key: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reservation: %w", err)
	}

	return &domain.ReservePaymentResult{
		Order:      &o,
		Payment:    &p,
		CreatedNew: true,
	}, nil
}

func (r *PostgresRepository) AttachStripeIntent(ctx context.Context, paymentID, ownerSessionHash, idempotencyKey, stripeIntentID string, status domain.PaymentStatus) (*domain.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin attach intent tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var p domain.Payment
	err = tx.QueryRow(ctx, `
		UPDATE payments
		SET stripe_payment_intent_id = COALESCE(stripe_payment_intent_id, $2),
		    status = CASE WHEN status = 'creating' THEN $3 ELSE status END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		          card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		          failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
	`, paymentID, stripeIntentID, status).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("attach stripe intent: %w", err)
	}

	if idempotencyKey != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE idempotency_keys
			SET status = 'completed', payment_id = $3, updated_at = NOW()
			WHERE owner_session_hash = $1 AND idempotency_key = $2
		`, ownerSessionHash, idempotencyKey, paymentID); err != nil {
			return nil, fmt.Errorf("complete idempotency key: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit attach intent: %w", err)
	}
	return &p, nil
}

func (r *PostgresRepository) MarkPaymentFailedAndReleaseIdempotency(ctx context.Context, paymentID, ownerSessionHash, idempotencyKey string, failureCode string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin mark failed tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET status = 'failed', failure_code = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'creating'
	`, paymentID, failureCode); err != nil {
		return fmt.Errorf("mark payment failed: %w", err)
	}

	if idempotencyKey != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE idempotency_keys
			SET status = 'failed', updated_at = NOW()
			WHERE owner_session_hash = $1 AND idempotency_key = $2
		`, ownerSessionHash, idempotencyKey); err != nil {
			return fmt.Errorf("mark idempotency failed: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) GetPaymentByID(ctx context.Context, paymentID string) (*domain.Payment, error) {
	return scanPaymentByID(ctx, r.pool, paymentID)
}

func (r *PostgresRepository) GetPaymentByStripeIntentID(ctx context.Context, stripeIntentID string) (*domain.Payment, error) {
	var p domain.Payment
	err := r.pool.QueryRow(ctx, `
		SELECT id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		       card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		       failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
		FROM payments
		WHERE stripe_payment_intent_id = $1
	`, stripeIntentID).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get payment by stripe intent id: %w", err)
	}
	return &p, nil
}

func (r *PostgresRepository) ClaimReconcileCooldown(ctx context.Context, paymentID string, minUpdatedAge, cooldown time.Duration) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE payments
		SET last_reconciled_at = NOW()
		WHERE id = $1
		  AND status NOT IN ('succeeded', 'canceled', 'failed')
		  AND updated_at <= NOW() - ($2 * INTERVAL '1 second')
		  AND (last_reconciled_at IS NULL OR last_reconciled_at <= NOW() - ($3 * INTERVAL '1 second'))
	`, paymentID, int(minUpdatedAge.Seconds()), int(cooldown.Seconds()))
	if err != nil {
		return false, fmt.Errorf("claim reconcile cooldown: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PostgresRepository) ApplyReconciledState(ctx context.Context, paymentID string, status domain.PaymentStatus, failureCode *string, card domain.CardMetadata, markOrderPaid bool) (*domain.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin reconcile tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var p domain.Payment
	err = tx.QueryRow(ctx, `
		UPDATE payments
		SET status = CASE WHEN status = 'succeeded' THEN status ELSE $2 END,
		    failure_code = CASE WHEN status = 'succeeded' THEN failure_code ELSE $3 END,
		    card_brand = COALESCE($4, card_brand),
		    card_last4 = COALESCE($5, card_last4),
		    exp_month = COALESCE($6, exp_month),
		    exp_year = COALESCE($7, exp_year),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		          card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		          failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
	`, paymentID, status, failureCode, card.Brand, card.Last4, card.ExpMonth, card.ExpYear).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("apply reconciled payment state: %w", err)
	}

	if markOrderPaid && p.Status == domain.PaymentStatusSucceeded {
		if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'paid', updated_at = NOW() WHERE id = $1`, p.OrderID); err != nil {
			return nil, fmt.Errorf("mark order paid during reconcile: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reconciled state: %w", err)
	}
	return &p, nil
}

func (r *PostgresRepository) CommitWebhookEvent(ctx context.Context, in domain.WebhookCommitInput) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin webhook tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Atomic event deduplication inside the same transaction.
	tag, err := tx.Exec(ctx, `
		INSERT INTO stripe_webhook_events (event_id, event_type, payment_id, stripe_created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (event_id) DO NOTHING
	`, in.EventID, in.EventType, in.PaymentID, in.StripeCreatedAt)
	if err != nil {
		return false, fmt.Errorf("insert stripe_webhook_events: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Already processed.
		return false, nil
	}

	// 2. Lock payment row and verify monotonic ordering + terminal immunity.
	var currentStatus domain.PaymentStatus
	var lastCreated int64
	var orderID string
	err = tx.QueryRow(ctx, `
		SELECT order_id, status, last_stripe_event_created_at
		FROM payments
		WHERE id = $1
		FOR UPDATE
	`, in.PaymentID).Scan(&orderID, &currentStatus, &lastCreated)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, domain.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("lock payment for webhook: %w", err)
	}

	// Once succeeded, ignore late non-succeeded events while keeping event_id recorded as deduplicated.
	if currentStatus == domain.PaymentStatusSucceeded {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit already-succeeded webhook dedupe: %w", err)
		}
		return false, nil
	}
	// Ignore strictly older out-of-order events.
	if in.StripeCreatedAt < lastCreated {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit stale webhook dedupe: %w", err)
		}
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET stripe_payment_intent_id = COALESCE(stripe_payment_intent_id, $2),
		    status = $3,
		    failure_code = $4,
		    card_brand = COALESCE($5, card_brand),
		    card_last4 = COALESCE($6, card_last4),
		    exp_month = COALESCE($7, exp_month),
		    exp_year = COALESCE($8, exp_year),
		    last_stripe_event_created_at = GREATEST(last_stripe_event_created_at, $9),
		    updated_at = NOW()
		WHERE id = $1
	`, in.PaymentID, nullableString(in.StripeIntentID), in.NewStatus, in.FailureCode,
		in.Card.Brand, in.Card.Last4, in.Card.ExpMonth, in.Card.ExpYear, in.StripeCreatedAt); err != nil {
		return false, fmt.Errorf("update payment from webhook: %w", err)
	}

	if in.MarkOrderPaid && in.NewStatus == domain.PaymentStatusSucceeded {
		if _, err := tx.Exec(ctx, `
			UPDATE orders SET status = 'paid', updated_at = NOW() WHERE id = $1
		`, orderID); err != nil {
			return false, fmt.Errorf("mark order paid from webhook: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit webhook tx: %w", err)
	}
	return true, nil
}

func (r *PostgresRepository) GetAdminOverview(ctx context.Context, filter domain.AdminFilter) (*domain.AdminOverview, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var summary domain.AdminSummary
	summary.Currency = domain.CurrencyTHB
	if err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) AS total_orders,
			COUNT(*) FILTER (WHERE status = 'paid') AS paid_orders,
			COUNT(*) FILTER (WHERE status = 'unpaid') AS unpaid_orders,
			COALESCE(SUM(amount_minor) FILTER (WHERE status = 'paid'), 0) AS total_revenue_minor
		FROM orders
	`).Scan(&summary.TotalOrders, &summary.PaidOrders, &summary.UnpaidOrders, &summary.TotalRevenueMinor); err != nil {
		return nil, fmt.Errorf("query admin summary: %w", err)
	}

	// Orders
	orderWhere := []string{"1=1"}
	orderArgs := []any{}
	oidx := 1
	if st := strings.TrimSpace(filter.Status); st == "paid" || st == "unpaid" {
		orderWhere = append(orderWhere, fmt.Sprintf("o.status = $%d", oidx))
		orderArgs = append(orderArgs, st)
		oidx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		orderWhere = append(orderWhere, fmt.Sprintf("(o.id::text ILIKE $%d OR o.sku_id ILIKE $%d OR o.item_name ILIKE $%d)", oidx, oidx, oidx))
		orderArgs = append(orderArgs, "%"+q+"%")
		oidx++
	}
	orderArgs = append(orderArgs, limit)
	orderRows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT o.id, o.sku_id, o.item_name, o.amount_minor, o.currency, o.status, o.created_at, o.updated_at
		FROM orders o
		WHERE %s
		ORDER BY o.created_at DESC
		LIMIT $%d
	`, strings.Join(orderWhere, " AND "), oidx), orderArgs...)
	if err != nil {
		return nil, fmt.Errorf("query admin orders: %w", err)
	}
	defer orderRows.Close()

	orders := make([]domain.Order, 0)
	for orderRows.Next() {
		var o domain.Order
		if err := orderRows.Scan(&o.ID, &o.SKUID, &o.ItemName, &o.AmountMinor, &o.Currency, &o.Status, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan admin order: %w", err)
		}
		orders = append(orders, o)
	}
	if err := orderRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin orders: %w", err)
	}

	if len(orders) > 0 {
		ids := make([]string, len(orders))
		for i := range orders {
			ids[i] = orders[i].ID
		}
		itemRows, err := r.pool.Query(ctx, `
			SELECT order_id, sku_id, item_name, quantity, unit_amount_minor, line_amount_minor, currency
			FROM order_items
			WHERE order_id = ANY($1::text[]::uuid[])
			ORDER BY id ASC
		`, ids)
		if err != nil {
			return nil, fmt.Errorf("query admin order items: %w", err)
		}
		defer itemRows.Close()
		byOrder := make(map[string][]domain.OrderItem, len(orders))
		for itemRows.Next() {
			var orderID string
			var it domain.OrderItem
			if err := itemRows.Scan(&orderID, &it.SKUID, &it.Name, &it.Quantity, &it.UnitAmountMinor, &it.LineAmountMinor, &it.Currency); err != nil {
				return nil, fmt.Errorf("scan admin order item: %w", err)
			}
			byOrder[orderID] = append(byOrder[orderID], it)
		}
		if err := itemRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate admin order items: %w", err)
		}
		for i := range orders {
			if items, ok := byOrder[orders[i].ID]; ok {
				orders[i].Items = items
			} else {
				orders[i].Items = []domain.OrderItem{}
			}
		}
	}

	// Payments (allowlisted columns only — never exp_month, exp_year, or secrets)
	payWhere := []string{"1=1"}
	payArgs := []any{}
	pidx := 1
	if st := strings.TrimSpace(filter.Status); st != "" && st != "paid" && st != "unpaid" {
		payWhere = append(payWhere, fmt.Sprintf("status = $%d", pidx))
		payArgs = append(payArgs, st)
		pidx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		payWhere = append(payWhere, fmt.Sprintf("(id::text ILIKE $%d OR order_id::text ILIKE $%d OR cardholder_name ILIKE $%d OR email ILIKE $%d)", pidx, pidx, pidx, pidx))
		payArgs = append(payArgs, "%"+q+"%")
		pidx++
	}
	payArgs = append(payArgs, limit)
	payRows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, order_id, status, amount_minor, currency, cardholder_name, email,
		       card_brand, card_last4, failure_code, created_at, updated_at
		FROM payments
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d
	`, strings.Join(payWhere, " AND "), pidx), payArgs...)
	if err != nil {
		return nil, fmt.Errorf("query admin payments: %w", err)
	}
	defer payRows.Close()

	payments := make([]domain.AdminPaymentDTO, 0)
	for payRows.Next() {
		var dto domain.AdminPaymentDTO
		if err := payRows.Scan(
			&dto.TransactionID, &dto.OrderID, &dto.Status, &dto.AmountMinor, &dto.Currency,
			&dto.CardholderName, &dto.Email, &dto.CardBrand, &dto.CardLast4,
			&dto.FailureCode, &dto.CreatedAt, &dto.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin payment: %w", err)
		}
		dto.FailureMessage = domain.SafeFailureMessage(dto.FailureCode)
		payments = append(payments, dto)
	}
	if err := payRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin payments: %w", err)
	}

	// Webhook events
	evRows, err := r.pool.Query(ctx, `
		SELECT event_id, event_type, payment_id, stripe_created_at, processed_at
		FROM stripe_webhook_events
		ORDER BY processed_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query admin webhook events: %w", err)
	}
	defer evRows.Close()

	events := make([]domain.WebhookEvent, 0)
	for evRows.Next() {
		var ev domain.WebhookEvent
		if err := evRows.Scan(&ev.EventID, &ev.EventType, &ev.PaymentID, &ev.StripeCreatedAt, &ev.ProcessedAt); err != nil {
			return nil, fmt.Errorf("scan admin webhook event: %w", err)
		}
		events = append(events, ev)
	}
	if err := evRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin webhook events: %w", err)
	}

	return &domain.AdminOverview{
		Summary:       summary,
		Orders:        orders,
		Payments:      payments,
		WebhookEvents: events,
	}, nil
}

func (r *PostgresRepository) ClearTestData(ctx context.Context) (*domain.ClearTestDataResult, error) {
	return r.clearTestData(ctx, nil)
}

func (r *PostgresRepository) DeleteTestOrders(ctx context.Context, orderIDs []string) (*domain.ClearTestDataResult, error) {
	if len(orderIDs) == 0 {
		return nil, domain.ErrNotFound
	}
	return r.clearTestData(ctx, orderIDs)
}

func (r *PostgresRepository) clearTestData(ctx context.Context, orderIDs []string) (*domain.ClearTestDataResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin clear test data tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if orderIDs != nil {
		// Lock orders before checking payments so checkout cannot reserve a new payment during deletion.
		rows, err := tx.Query(ctx, `SELECT id FROM orders WHERE id = ANY($1::text[]::uuid[]) ORDER BY id FOR UPDATE`, orderIDs)
		if err != nil {
			return nil, fmt.Errorf("lock selected test orders: %w", err)
		}
		locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, fmt.Errorf("read selected test orders: %w", err)
		}
		if len(locked) != len(orderIDs) {
			return nil, domain.ErrNotFound
		}

		rows, err = tx.Query(ctx, `SELECT status FROM payments WHERE order_id = ANY($1::text[]::uuid[]) ORDER BY id FOR UPDATE`, orderIDs)
		if err != nil {
			return nil, fmt.Errorf("lock payments for selected test orders: %w", err)
		}
		statuses, err := pgx.CollectRows(rows, pgx.RowTo[domain.PaymentStatus])
		if err != nil {
			return nil, fmt.Errorf("read payments for selected test orders: %w", err)
		}
		for _, status := range statuses {
			if !status.IsTerminal() {
				return nil, domain.ErrPaymentInProgress
			}
		}
	}

	// A nil list is used only by the full reset. Delete children before their parent rows.
	evTag, err := tx.Exec(ctx, `
		DELETE FROM stripe_webhook_events
		WHERE $1::text[] IS NULL OR payment_id IN (
			SELECT id FROM payments WHERE order_id = ANY($1::text[]::uuid[])
		)
	`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("delete stripe_webhook_events: %w", err)
	}
	idemTag, err := tx.Exec(ctx, `
		DELETE FROM idempotency_keys
		WHERE $1::text[] IS NULL OR payment_id IN (
			SELECT id FROM payments WHERE order_id = ANY($1::text[]::uuid[])
		)
	`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("delete idempotency_keys: %w", err)
	}
	payTag, err := tx.Exec(ctx, `DELETE FROM payments WHERE $1::text[] IS NULL OR order_id = ANY($1::text[]::uuid[])`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("delete payments: %w", err)
	}
	ordTag, err := tx.Exec(ctx, `DELETE FROM orders WHERE $1::text[] IS NULL OR id = ANY($1::text[]::uuid[])`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("delete orders: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit clear test data: %w", err)
	}

	return &domain.ClearTestDataResult{
		Orders:          ordTag.RowsAffected(),
		Payments:        payTag.RowsAffected(),
		IdempotencyKeys: idemTag.RowsAffected(),
		WebhookEvents:   evTag.RowsAffected(),
	}, nil
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func scanPaymentByID(ctx context.Context, q rowQuerier, paymentID string) (*domain.Payment, error) {
	var p domain.Payment
	err := q.QueryRow(ctx, `
		SELECT id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		       card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		       failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
		FROM payments
		WHERE id = $1
	`, paymentID).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan payment by id: %w", err)
	}
	return &p, nil
}

func scanActivePaymentForOrder(ctx context.Context, q rowQuerier, orderID string) (*domain.Payment, error) {
	var p domain.Payment
	err := q.QueryRow(ctx, `
		SELECT id, order_id, owner_session_hash, stripe_payment_intent_id, cardholder_name, email,
		       card_brand, card_last4, exp_month, exp_year, amount_minor, currency, status,
		       failure_code, last_stripe_event_created_at, last_reconciled_at, created_at, updated_at
		FROM payments
		WHERE order_id = $1 AND status NOT IN ('canceled', 'failed')
		ORDER BY created_at DESC
		LIMIT 1
	`, orderID).Scan(
		&p.ID, &p.OrderID, &p.OwnerSessionHash, &p.StripePaymentIntentID, &p.CardholderName, &p.Email,
		&p.CardBrand, &p.CardLast4, &p.ExpMonth, &p.ExpYear, &p.AmountMinor, &p.Currency, &p.Status,
		&p.FailureCode, &p.LastStripeEventCreatedAt, &p.LastReconciledAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func nullableString(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}
