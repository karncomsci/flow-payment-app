# Data Model & Validation Specification: Guest Card Checkout (THB)

**Feature**: `001-guest-card-checkout` | **Date**: 2026-12-15 | **Spec**: [spec.md](./spec.md)

## 1. PostgreSQL Schema (`backend/migrations/`)

All monetary values use integer `BIGINT` minor units (`amount_minor` in satang) and lowercase `'thb'`. No raw PAN, full card number, CVV/CVC, or `clientSecret` is ever stored in PostgreSQL.

### 1.1 `catalog_skus`
Server-authoritative catalog of ≥ 100 deterministic sample items priced from `฿10.00` (`1000` satang) to `฿199.00` (`19900` satang).

| Column | Type | Constraints / Notes |
|---|---|---|
| `id` | `TEXT` | `PRIMARY KEY` (e.g., `sku_demo_thb_001` .. `sku_demo_thb_120`, including `sku_demo_thb_19900`) |
| `name` | `TEXT` | `NOT NULL` (searchable item title) |
| `category` | `TEXT` | `NOT NULL` (filterable category, e.g., `Digital Tools`, `Lab Kits`, `Templates`, `Vouchers`) |
| `description` | `TEXT` | `NOT NULL` |
| `amount_minor` | `BIGINT` | `NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 19900)` |
| `currency` | `TEXT` | `NOT NULL DEFAULT 'thb' CHECK (currency = 'thb')` |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

- **Indexes**: `idx_catalog_skus_active_category ON catalog_skus (is_active, category, amount_minor)`.

### 1.2 `orders`
Per-session unpaid or paid checkout orders created from `catalog_skus` (isolated per `owner_session_hash`).

| Column | Type | Constraints / Notes |
|---|---|---|
| `id` | `UUID` | `PRIMARY KEY DEFAULT gen_random_uuid()` |
| `owner_session_hash` | `TEXT` | `NOT NULL` (SHA-256 hex digest of guest session ID) |
| `sku_id` | `TEXT` | `NOT NULL REFERENCES catalog_skus(id)` |
| `item_name` | `TEXT` | `NOT NULL` (snapshot from `catalog_skus` at order creation/item switch) |
| `amount_minor` | `BIGINT` | `NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 99999900)` |
| `currency` | `TEXT` | `NOT NULL DEFAULT 'thb' CHECK (currency = 'thb')` |
| `status` | `TEXT` | `NOT NULL DEFAULT 'unpaid' CHECK (status IN ('unpaid', 'paid'))` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

- **Indexes**: `idx_orders_owner_status ON orders (owner_session_hash, status, updated_at DESC)`.

### 1.3 `payments`
Single payment authorization and settlement lifecycle per order.

| Column | Type | Constraints / Notes |
|---|---|---|
| `id` | `UUID` | `PRIMARY KEY DEFAULT gen_random_uuid()` |
| `order_id` | `UUID` | `NOT NULL REFERENCES orders(id)` |
| `owner_session_hash` | `TEXT` | `NOT NULL` |
| `stripe_payment_intent_id` | `TEXT` | `NULL UNIQUE` (populated once Stripe returns `pi_...`; multiple `NULL`s permitted during initial reservation) |
| `cardholder_name` | `TEXT` | `NOT NULL` (PII; redacted in logs) |
| `email` | `TEXT` | `NOT NULL` (PII; redacted in logs) |
| `card_brand` | `TEXT` | `NULL` (e.g., `visa`, `mastercard`) |
| `card_last4` | `CHAR(4)` | `NULL` |
| `exp_month` | `SMALLINT` | `NULL CHECK (exp_month IS NULL OR (exp_month >= 1 AND exp_month <= 12))` (optional non-sensitive gateway metadata; omitted from receipt view per FR-014) |
| `exp_year` | `SMALLINT` | `NULL CHECK (exp_year IS NULL OR exp_year >= 2024)` (omitted from receipt view per FR-014) |
| `amount_minor` | `BIGINT` | `NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 99999900)` |
| `currency` | `TEXT` | `NOT NULL DEFAULT 'thb' CHECK (currency = 'thb')` |
| `status` | `TEXT` | `NOT NULL CHECK (status IN ('creating', 'requires_payment_method', 'requires_action', 'processing', 'succeeded', 'canceled', 'failed'))` |
| `failure_code` | `TEXT` | `NULL` (allowlisted safe code; never raw gateway message) |
| `last_stripe_event_created_at` | `BIGINT` | `NOT NULL DEFAULT 0` (monotonic out-of-order webhook guard) |
| `last_reconciled_at` | `TIMESTAMPTZ` | `NULL` (DB-backed cooldown for `GET` reconciliation fallback) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

- **Critical Partial Unique Index** (enforces **at most one active or succeeded payment per order**):
  ```sql
  CREATE UNIQUE INDEX idx_payments_one_active_or_paid_per_order
    ON payments (order_id)
    WHERE status NOT IN ('canceled', 'failed');
  ```
- **Indexes**: `idx_payments_owner_created ON payments (owner_session_hash, created_at DESC)`.

### 1.4 `idempotency_keys`
Binds HTTP `Idempotency-Key` headers to a specific session owner and normalized request hash. **Never stores `clientSecret`**.

| Column | Type | Constraints / Notes |
|---|---|---|
| `owner_session_hash` | `TEXT` | `NOT NULL` |
| `idempotency_key` | `TEXT` | `NOT NULL CHECK (char_length(idempotency_key) BETWEEN 8 AND 128)` |
| `request_hash` | `CHAR(64)` | `NOT NULL` (SHA-256 of normalized `orderId + cardholderName + email`) |
| `payment_id` | `UUID` | `NULL REFERENCES payments(id)` |
| `status` | `TEXT` | `NOT NULL CHECK (status IN ('in_progress', 'completed', 'failed'))` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

- **Primary Key**: `PRIMARY KEY (owner_session_hash, idempotency_key)`.

### 1.5 `stripe_webhook_events`
Deduplication ledger ensuring each verified Stripe event is committed at most once within the same transaction as `payments` and `orders`.

| Column | Type | Constraints / Notes |
|---|---|---|
| `event_id` | `TEXT` | `PRIMARY KEY` (Stripe `evt_...`) |
| `event_type` | `TEXT` | `NOT NULL` |
| `payment_id` | `UUID` | `NULL REFERENCES payments(id)` |
| `stripe_created_at` | `BIGINT` | `NOT NULL` |
| `processed_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

### 1.6 Admin Inspection & Test-Data Reset Scope
- **Inspection**: Admin overview queries read `orders`, `payments` (projecting only safe metadata: never PAN, CVV, `exp_month`/`exp_year`, or `clientSecret`), and `stripe_webhook_events`.
- **Test-Data Reset (Non-Production / Test Mode Only)**: Executes inside a single database transaction deleting transactional rows in foreign-key-safe order (`stripe_webhook_events`, `idempotency_keys`, `payments`, `orders`) while preserving `catalog_skus` untouched. Blocked unconditionally when `APP_ENV == "production"` or live Stripe credentials (`sk_live_`) are present.

---

## 2. Canonical Payment State Machine

| State | Trigger / Source | Transitions Allowed To | Payable (`clientSecret` via Stripe `Get`)? | Receipt Visible? |
|---|---|---|---|---|
| `creating` | Initial DB reservation (`SELECT ... FOR UPDATE` on `orders`) | `requires_payment_method`, `requires_action`, `processing`, `succeeded`, `canceled`, `failed` | No (`409` if `< 15–30s`, else reconcile) | No |
| `requires_payment_method` | PI created, or `payment_intent.payment_failed` (card declined; `failure_code` stored) | `requires_action`, `processing`, `succeeded`, `canceled` | Yes | No |
| `requires_action` | Stripe PI requires 3DS/SCA challenge | `requires_payment_method`, `processing`, `succeeded`, `canceled` | Yes | No |
| `processing` | Async processing | `requires_payment_method`, `succeeded`, `canceled` | No | No |
| `succeeded` | Verified `payment_intent.succeeded` (`amount_received == amount_minor`, `orders.status = 'paid'`) | *(Terminal — immune to late `payment_failed`/`processing`)* | No | **Yes** |
| `canceled` | Verified `payment_intent.canceled` (or stale `>= 20h` cleanup) | *(Terminal)* | No | No |
| `failed` | Non-retryable error during `creating` before a usable PI exists | *(Terminal — releases partial unique index)* | No | No |

---

## 3. Shared Validation Rules (Zod & Go)

- **Cardholder Name**:
  1. Normalize with Unicode `NFC`, then trim leading/trailing whitespace.
  2. Length measured in **Unicode code points** (`[...name].length` in JS, `utf8.RuneCountInString(name)` in Go): must be **2 to 100** code points.
  3. Allowed characters: Unicode letters (`\p{L}`), Unicode combining marks (`\p{M}`), ASCII spaces (` `), hyphens (`-`), and periods (`.`).
  4. Must contain at least one `\p{L}` letter (rejects `"---"`, `"..."`, or combining-marks-only strings).
- **Email**:
  1. Trim whitespace and lowercase-normalize.
  2. Length `<= 254` chars; validated using a shared email format policy and identical positive/negative test fixtures across Zod and Go `net/mail` + domain-dot check.
- **Failure Code Allowlist (`failure_code` → `failureMessage`)**:
  - `card_declined` → `"Your card was declined. Please check your card details or try another card."`
  - `insufficient_funds` → `"Your card has insufficient funds. Please try another card."`
  - `expired_card` → `"This card has expired. Please use another card."`
  - `incorrect_cvc` → `"The card security code (CVV) is incorrect. Please check and try again."`
  - `authentication_required` / `3ds_canceled` → `"Card authentication was not completed. Please try again or use another card."`
  - `processing_error` / *(any other code)* → `"Payment could not be completed. Please try again with another card."`
