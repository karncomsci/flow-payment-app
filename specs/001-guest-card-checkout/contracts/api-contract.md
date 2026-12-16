# API Contract Specification: Guest Card Checkout (THB)

**Feature**: `001-guest-card-checkout` | **Date**: 2026-12-15 | **Spec**: [../spec.md](../spec.md)

## Global Transport & Security Policies

- **Browser Access Topology**: Frontend Next.js `rewrites()` proxies `/api/v1/:path*` (and `/health`) same-origin to `BACKEND_API_ORIGIN`. Stripe webhooks hit the Go backend directly.
- **Guest & Admin Session Cookies**: Guest sessions use an HMAC-SHA256-signed `HttpOnly; SameSite=Lax` cookie (`Secure` when HTTPS; 24h TTL; verified via `hmac.Equal` using `CHECKOUT_SESSION_SECRET` ≥ 32 bytes). Admin sessions use a separate domain-separated HMAC-SHA256-signed `HttpOnly; SameSite=Lax` cookie (`flow_admin_session`, `Secure` when HTTPS; 8h TTL) issued only after constant-time password verification against `ADMIN_PASSWORD`. Browser state-changing `POST` endpoints validate `Origin` / `Referer`.
- **Content-Type & Strict JSON**: All JSON requests require `Content-Type: application/json` and reject unknown JSON fields (`DisallowUnknownFields`).
- **Body Limits**: Fiber global `BodyLimit = 256 * 1024` (256KB for webhooks); payment/checkout route middleware enforces `<= 16 * 1024` (16KB).
- **Caching**: All `/api/v1/checkout/*`, `/api/v1/payments/*`, and `/api/v1/admin/*` responses MUST include `Cache-Control: no-store`.
- **Error Envelope**:
  ```json
  {
    "error": {
      "code": "VALIDATION_ERROR",
      "message": "Invalid input provided.",
      "fields": { "email": "Please enter a valid email address." }
    }
  }
  ```

---

## Endpoints

### 1. `GET /health`
- **Purpose**: Service liveness + PostgreSQL ping (timeout `3–5s` to tolerate Neon scale-to-zero cold wake).
- **Responses**:
  - `200 OK`: `{ "status": "ok" }`
  - `503 Service Unavailable`: `{ "status": "unavailable" }` (never leaks internal DB details)

### 2. `GET /api/v1/catalog/skus`
- **Purpose**: List, search, and filter the ≥ 100 server-priced THB sample catalog items (`฿10.00`–`฿199.00`).
- **Query Params**: `q` (optional substring match on name/description), `category` (optional), `minPriceMinor` (optional int64), `maxPriceMinor` (optional int64), `limit` (default `50`, max `200`), `offset` (default `0`).
- **Response `200 OK`**:
  ```json
  {
    "items": [
      {
        "skuId": "sku_demo_thb_19900",
        "name": "Pro Checkout Starter Kit",
        "category": "Digital Tools",
        "description": "Server-priced sample item for THB test checkout.",
        "amountMinor": 19900,
        "currency": "thb"
      }
    ],
    "total": 120,
    "categories": ["Digital Tools", "Lab Kits", "Templates", "Vouchers"]
  }
  ```

### 3. `POST /api/v1/checkout/session`
- **Purpose**: Initialize or refresh a guest checkout session cookie, select/switch an item on an unpaid order, or create a fresh unpaid order (`startNew: true` for `"Start New Order"` after settlement).
- **Request Body**:
  ```json
  {
    "skuId": "sku_demo_thb_19900",
    "startNew": false
  }
  ```
  *(Both fields optional; if `skuId` omitted, defaults to `sku_demo_thb_19900`. Switching `skuId` is rejected with `409` if the current order already has an active/succeeded payment; pass `startNew: true` to create a fresh unpaid order.)*
- **Response `200 OK` / `201 Created`**:
  Sets `HttpOnly; SameSite=Lax` guest cookie if absent/expired and returns:
  ```json
  {
    "orderId": "550e8400-e29b-41d4-a716-446655440000",
    "skuId": "sku_demo_thb_19900",
    "itemName": "Pro Checkout Starter Kit",
    "description": "Server-priced sample item for THB test checkout.",
    "amountMinor": 19900,
    "currency": "thb",
    "status": "unpaid",
    "activeTransactionId": null
  }
  ```

### 4. `POST /api/v1/payments/intents`
- **Purpose**: Reserve a payment record in PostgreSQL (`creating`) and create/reuse a Stripe `PaymentIntent` for the session-owned unpaid order.
- **Required Headers**: `Idempotency-Key` (8–128 chars), valid guest session cookie.
- **Request Body** (rejects `amount` or `currency` via `DisallowUnknownFields`):
  ```json
  {
    "orderId": "550e8400-e29b-41d4-a716-446655440000",
    "cardholderName": "สมชาย ใจดี",
    "email": "somchai@example.com"
  }
  ```
- **Responses**:
  - `201 Created` (new PI) or `200 OK` (authorized idempotent replay / existing payable PI):
    ```json
    {
      "transactionId": "a1b2c3d4-e5f6-4789-9012-abcdef123456",
      "orderId": "550e8400-e29b-41d4-a716-446655440000",
      "clientSecret": "pi_3Qx..._secret_...",
      "amountMinor": 19900,
      "currency": "thb",
      "status": "requires_payment_method"
    }
    ```
    *(`clientSecret` is re-fetched live from Stripe ONLY while status is `requires_payment_method` or `requires_action`; otherwise `null`.)*
  - `400 Bad Request` / `422 Unprocessable Entity`: Invalid JSON, unknown fields, missing `Idempotency-Key`, or Zod-aligned validation errors.
  - `401 Unauthorized` / `403 Forbidden`: Missing or mismatched guest session owner / invalid `Origin`.
  - `409 Conflict`: Order already `paid`/`succeeded`, `Idempotency-Key` reused with different normalized payload, or concurrent `creating` request in progress (`Retry-After` included).
  - `429 Too Many Requests`: Rate limit exceeded (`Retry-After` header).

### 5. `GET /api/v1/payments/:id`
- **Purpose**: Poll or check authoritative server-persisted payment status and render `PaymentReceipt` once `succeeded`.
- **Auth**: Requires matching `owner_session_hash` cookie (`403`/`404` otherwise).
- **Reconciliation Guard**: In `stripe` mode only (disabled in `mock` mode), if status is non-terminal, `updated_at` is older than `10s`, and `last_reconciled_at` cooldown (`10–15s`) has elapsed, performs a bounded `PaymentIntents.Get` (with `latest_charge` expansion) and applies the same invariants as the webhook handler.
- **Response `200 OK`** (never returns `clientSecret`; **omits card expiration date per FR-014**):
  ```json
  {
    "transactionId": "a1b2c3d4-e5f6-4789-9012-abcdef123456",
    "orderId": "550e8400-e29b-41d4-a716-446655440000",
    "status": "succeeded",
    "amountMinor": 19900,
    "currency": "thb",
    "cardholderName": "สมชาย ใจดี",
    "email": "somchai@example.com",
    "cardBrand": "visa",
    "cardLast4": "4242",
    "failureMessage": null,
    "updatedAt": "2026-12-15T12:00:05Z"
  }
  ```
  *(Note: `cardBrand`, `cardLast4`, and `failureMessage` are nullable; if `cardBrand`/`cardLast4` are temporarily `null`, the UI renders `"Card payment"` and never `"**** null"`.)*

### 6. `POST /api/v1/webhooks/stripe`
- **Purpose**: Receive signed Stripe events (`payment_intent.succeeded`, `payment_intent.payment_failed`, `payment_intent.processing`, `payment_intent.canceled`).
- **Headers**: `Stripe-Signature`. No tight IP rate limiting applied.
- **Processing**:
  1. Read exact raw request bytes via `c.BodyRaw()` prior to any body-parsing middleware; verify signature via `webhook.ConstructEvent` aligned with `stripe.APIVersion`.
  2. Verify `livemode == false` (Test Mode). If `metadata.app_env` differs from current `APP_ENV`, return `200` (ignored foreign env).
  3. Look up payment by `metadata.payment_id` (fallback `stripe_payment_intent_id`); verify `currency == "thb"` and (on `payment_intent.succeeded` only) `amount_received == amount_minor`.
  4. **Outside DB tx**: Extract `latest_charge.payment_method_details.card` (`brand`, `last4`, `exp_month`, `exp_year`), calling Stripe if `latest_charge` is an unexpanded ID (transient Stripe failures return `503`).
  5. **Inside one DB tx**: Insert `stripe_webhook_events(event_id)` (`ON CONFLICT DO NOTHING`), enforce `event.created >= last_stripe_event_created_at`, apply monotonic transition (`payment_failed` keeps `requires_payment_method`), update `orders.status = 'paid'` on `succeeded`, commit, and return `200`.
- **Responses**: `200 OK` (committed, duplicate `event_id`, or ignored foreign/unsubscribed event), `400 Bad Request` (invalid signature or malformed payload), `500`/`503` (transient DB/Stripe error for retry).

### 7. `POST /api/v1/admin/login`
- **Purpose**: Authenticate an administrator using `ADMIN_PASSWORD` (constant-time compare) and issue an isolated `HttpOnly; SameSite=Lax` admin session cookie (`flow_admin_session`).
- **Security**: Requires `Origin`/`Referer` check, `16KB` body limit, `DisallowUnknownFields`, strict rate limiting, and fails closed (`503`) if `ADMIN_PASSWORD` is unset. Never logs password values.
- **Request Body**: `{ "password": "..." }`
- **Responses**: `200 OK` (`{ "authenticated": true, "canClearTestData": true }`), `401 Unauthorized`, `429 Too Many Requests`, `503 Service Unavailable`.

### 8. `POST /api/v1/admin/logout`
- **Purpose**: Clear the `flow_admin_session` cookie (`Origin`/`Referer` checked).
- **Responses**: `200 OK` (`{ "authenticated": false }`).

### 9. `GET /api/v1/admin/overview`
- **Purpose**: Inspect orders, payment attempts (allowlisted safe metadata only — never PAN, CVV, `expMonth`/`expYear`, or `clientSecret`), and processed webhook events.
- **Auth**: Requires valid `flow_admin_session` cookie (`401 Unauthorized` otherwise).
- **Query Params**: `status` (optional payment/order status filter), `q` (optional search across order/payment ID, cardholder name, email), `limit` (default `50`, max `200`).
- **Response `200 OK`**:
  ```json
  {
    "summary": {
      "totalOrders": 12,
      "paidOrders": 8,
      "unpaidOrders": 4,
      "totalRevenueMinor": 159200,
      "currency": "thb",
      "canClearTestData": true
    },
    "orders": [],
    "payments": [],
    "webhookEvents": []
  }
  ```

### 10. `POST /api/v1/admin/clear-test-data`
- **Purpose**: Atomically delete transactional test records (`stripe_webhook_events`, `idempotency_keys`, `payments`, `orders`) while preserving `catalog_skus`.
- **Auth & Fail-Closed Guard**: Requires a valid `flow_admin_session` cookie, an allowed `Origin`/`Referer`, and explicit confirmation `{ "confirm": "CLEAR_TEST_DATA" }`. Allowed in non-production with the mock gateway or a Stripe test key. Live Stripe credentials and production environments receive `403 Forbidden`.
- **Response `200 OK`**:
  ```json
  {
    "cleared": {
      "orders": 12,
      "payments": 10,
      "idempotencyKeys": 10,
      "webhookEvents": 14
    }
  }
  ```

### 11. `GET /api/v1/payments/:id/receipt`
- **Purpose**: Fetch allowlisted receipt JSON for a server-confirmed (`succeeded`) payment using either the owning guest session cookie OR a valid time-limited HMAC-SHA256 `token` query parameter (supports `/receipt/:id?token=...` opened from email on any device).
- **Headers**: `Cache-Control: no-store`.
- **Responses**: `200 OK` (allowlisted receipt DTO + `itemName` + `pdfDownloadPath`, omitting `clientSecret`, PAN, CVV, and card expiry), `401 Unauthorized` / `403 Forbidden`, `404 Not Found`, `409 Conflict` (payment not yet `succeeded`).

### 12. `GET /api/v1/payments/:id/receipt.pdf`
- **Purpose**: Stream a server-generated `application/pdf` receipt for a server-confirmed (`succeeded`) payment.
- **Auth**: Owning guest session cookie OR valid signed `token` query parameter bound to `payment_id`.
- **Headers**: `Content-Type: application/pdf`, `Content-Disposition: attachment; filename="receipt-<short-id>.pdf"`, `Cache-Control: no-store`.
- **Responses**: `200 OK` (`application/pdf` bytes), `401`/`403`, `404`, `409` (not `succeeded`).

### 13. `POST /api/v1/payments/:id/receipt/email`
- **Purpose**: Generate a 7-day signed receipt download link and send the receipt email to the payment's recorded `email` address via Resend (`RESEND_API_KEY`) or SMTP (`SMTP_HOST`), or return preview confirmation when no outbound email provider is configured.
- **Auth**: Requires matching owning guest session cookie + `Origin`/`Referer` check + rate limit.
- **Response `200 OK`**:
  ```json
  {
    "sent": true,
    "deliveryMode": "resend",
    "recipient": "somchai@example.com",
    "receiptUrl": "https://flow-payment-frontend.vercel.app/receipt/<id>?token=...",
    "pdfUrl": "https://flow-payment-frontend.vercel.app/api/v1/payments/<id>/receipt.pdf?token=..."
  }
  ```

### 11. `POST /api/v1/admin/delete-test-orders`

Requires the same admin session, origin check, and test-mode guard as full reset. The request must contain `confirm: "DELETE_TEST_ORDERS"` and an `orderIds` array of 1 to 100 distinct UUIDs.

The endpoint atomically deletes those orders and their related payments, payment idempotency keys, and webhook records from the app. If an order is missing or has a non-terminal payment, it returns `409 Conflict` and preserves the whole selection. Catalog SKUs and unselected orders are preserved. A successful response contains the same row counts as full reset under the `deleted` key.
