# Payment Web Application Specification & Engineering Prompt

## 1. Role
- You are a Principal Full-Stack Engineer and Application Security Specialist specializing in **Go (Fiber v2)**, **Next.js (App Router, TypeScript, Tailwind CSS)**, **Stripe PaymentIntents & Split Elements**, **PostgreSQL (`pgx/v5`)**, **Playwright E2E testing**, and **PCI-DSS scope-minimized payment architecture**.

---

## 2. Objective
Build a production-structured Payment Web Application using **Stripe Test Mode** designed to minimize PCI-DSS scope in a clean monorepo:
- **Frontend**: Next.js (App Router, TypeScript) + Tailwind CSS + Stripe Split Elements (`@stripe/stripe-js`, `@stripe/react-stripe-js`) with pinned lockfile versions.
- **Backend**: Go (`go 1.23` or `1.24`) REST API using Fiber v2 + pinned Official Stripe Go SDK (`github.com/stripe/stripe-go/v81` locked in `go.mod`/`go.sum`, aligned with `stripe.APIVersion`).
- **Database**: PostgreSQL 16 (Docker Compose locally; Neon/managed pooled PostgreSQL for Vercel deployment using Stripe Test Mode).
- **Testing**:
  - **Backend**: Go unit tests + real PostgreSQL integration tests + Vercel `net/http` (`adaptor.FiberApp`) handler contract tests.
  - **Frontend**: Two-profile Playwright E2E tests (`checkout-mock` offline CI gate + `stripe-test` live sandbox gate).
- **Delivery**: Verified locally first, committed cleanly in Git ready for GitHub, and configured for **Vercel deployment using Stripe Test Mode**.

---

## 3. Core Architectural Invariants (Non-Negotiable)

### 3.1 Server-Owned THB Pricing in Satang (`amount_minor`)
- **Never** accept `amount` or `currency` from the browser.
- Separate **Catalog SKUs** from **Per-Session Orders**:
  - Seed deterministic demo SKUs in PostgreSQL (e.g., `sku_demo_thb_19900` = `19900` satang / `฿199.00`).
  - `POST /api/v1/checkout/session` creates or returns an unpaid `order` bound to the caller's `owner_session_hash` (so concurrent E2E tests and repeated Vercel Test Mode checkouts never collide on a single static order).
- Represent money exclusively as `int64` (Go) / `BIGINT` (PostgreSQL) `amount_minor` in **satang** (`฿199.00` = `19900`) and lowercase `"thb"`.
- Enforce server and DB `CHECK` constraints (`amount_minor >= 1000` [฿10.00 Stripe THB minimum] and `amount_minor <= 99999900`, `currency = 'thb'`). Format satang to Baht (`฿`) only in the UI.

### 3.2 Same-Origin Proxy Topology & Guest Session Ownership
- Deploy as **two Vercel Projects** (`frontend` and `backend` Root Directories), while avoiding `*.vercel.app` Public Suffix List (PSL) cross-site cookie blocking (Safari ITP / Firefox ETP / third-party cookie restrictions):
  - **Frontend Same-Origin Proxy**: Configure `frontend/next.config.ts` `rewrites()` to proxy `/api/v1/:path*` (and `/health` if needed) to server-side `BACKEND_API_ORIGIN` (Stripe webhooks still hit the `backend` Vercel origin directly).
  - **Guest Checkout Session**: Issue an HMAC-SHA256-signed `HttpOnly; SameSite=Lax` cookie (`Secure` on HTTPS, 24h TTL, verified via `hmac.Equal` with `CHECKOUT_SESSION_SECRET` >= 32 bytes). Store `owner_session_hash` on both `orders` and `payments`.
  - Enforce `Origin` / `Referer` validation on browser state-changing `POST` endpoints.

### 3.3 One Payable/Succeeded Payment per Order & DB-First Reservation
- Separate HTTP retry idempotency (`Idempotency-Key` header) from order-level duplicate-charge protection.
- Reserve the payment row in PostgreSQL **before** calling Stripe, and **never hold an open DB transaction during external Stripe HTTP calls**:
  - Lock the target `order` row (`SELECT ... FOR UPDATE`) inside a short reservation transaction, verify ownership and that `orders.status != 'paid'`, insert/reuse the `creating` payment row, commit, and then call Stripe.
  - Enforce **at most one active or succeeded payment per `order_id`** via partial unique index:
    `CREATE UNIQUE INDEX idx_payments_one_active_or_paid_per_order ON payments (order_id) WHERE status NOT IN ('canceled', 'failed');`
  - Enforce `UNIQUE (stripe_payment_intent_id)` on `payments`.
- Bind `Idempotency-Key` to `(owner_session_hash, idempotency_key)` with a normalized canonical request payload hash (`orderId` + NFC-trimmed `cardholderName` + lowercased `email`):
  - Same key + same payload while `in_progress` -> `409 Conflict` (`REQUEST_IN_PROGRESS` + `Retry-After`).
  - Same key + same payload after reservation -> return authorized payment state (re-fetching `clientSecret` live from Stripe `PaymentIntents.Get` **only** if still payable; **never** store `clientSecret` in `idempotency_keys` or `payments`).
  - Same key + different payload -> `409 Conflict`.
- **Stale `creating` Lease & 24h Reconciliation**:
  - If `creating` has `stripe_payment_intent_id IS NULL`: return `409` if younger than `15–30s` (in-flight); if older (`>= 15–30s`) within `< 20h`, retry Stripe `PaymentIntents.New` with the deterministic Stripe idempotency key derived from `payment_id`; if `>= 20h` (near/past Stripe's 24h idempotency window), reconcile via `PaymentIntents.Search` (`metadata['payment_id']:'...'`) or cancel stale state before creating a new attempt.
  - Attach `metadata.payment_id`, `metadata.order_id`, and `metadata.app_env` (`local` | `preview` | `production`) on every `PaymentIntent` (**zero PII** in Stripe metadata).

### 3.4 Canonical Payment State Machine & Source-of-Truth Receipt
Use this single canonical state machine across PostgreSQL `CHECK` constraints, Go `domain`, API DTOs, and TypeScript types:

| DB / API `status` | Stripe PI Status / Trigger | Payable (`clientSecret` returned on `POST` replay?) | Frontend Behavior |
|---|---|---|---|
| `creating` | Reserved in DB before Stripe returns `pi_...` | No (`409` if < 15–30s, else reconcile) | Wait / retry bootstrap |
| `requires_payment_method` | PI created, or `payment_intent.payment_failed` (card declined; PI remains reusable) | Yes (live `PaymentIntents.Get`) | Allow card entry / retry with safe `failureMessage`; during post-confirm polling, keep polling |
| `requires_action` | 3DS / SCA challenge required | Yes (live `PaymentIntents.Get`) | Complete Stripe.js 3DS modal or poll after challenge |
| `processing` | Async payment processing | No (`clientSecret: null`) | Show `"Verifying payment..."` & poll `GET /api/v1/payments/:id` |
| `succeeded` | Webhook (`payment_intent.succeeded`) + `orders.status = 'paid'` (terminal) | No (`clientSecret: null`, new intents -> `409`) | Render `PaymentReceipt` |
| `canceled` | `payment_intent.canceled` (terminal) | No (`clientSecret: null`) | Show canceled state |
| `failed` | Non-retryable failure during `creating` before usable PI exists (terminal; releases partial index) | No | Allow fresh payment attempt on unpaid order |

- **Receipt Source of Truth**: Use card-only (`payment_method_types: ["card"]`) and automatic capture (`capture_method: "automatic"`). Never render `PaymentReceipt` solely from browser `stripe.confirmCardPayment(...)` resolution. After browser confirmation, show `"Verifying payment..."` and poll `GET /api/v1/payments/:id` with bounded exponential backoff + timeout across **all non-terminal states** (`creating`, `requires_payment_method`, `requires_action`, `processing`) until `status === "succeeded"` (or `canceled`/timeout).

---

## 4. Execution Rules & Environment Hygiene
- **Plan -> Execute**: Output the exact folder structure, PostgreSQL schema, API contract, and sequence diagram first, then immediately proceed into Phase 1 (do not stall unless external credentials are required at Phase 5/6).
- **Zero Hardcoded Secrets**:
  - Keep secrets strictly in `.env.local` locally (never committed) and Vercel Environment Variables (`Secret` type) in deployment. Commit `.env.example` in both `frontend/` and `backend/` with placeholders only.
  - **Frontend `.env.local`** (`NEXT_PUBLIC_*` are baked at `next build` time — never place secrets here):
    - `NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY`
    - `NEXT_PUBLIC_E2E_MOCK_STRIPE` (`false` by default)
    - `BACKEND_API_ORIGIN` (server-side Next.js rewrite target; e.g., `http://localhost:8080` locally)
  - **Backend `.env.local`**:
    - `APP_ENV` (`development` | `test` | `production`), `PORT` (optional when `VERCEL=1`, default `8080` locally)
    - `DATABASE_URL` (runtime pooled URL; enforce `sslmode=require` or `verify-full` when `VERCEL=1` or `APP_ENV=production`)
    - `DIRECT_DATABASE_URL` (unpooled direct PostgreSQL URL used strictly by `cmd/migrate`)
    - `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET` (note: local `stripe listen` generates a CLI secret distinct from the hosted Vercel Test Mode webhook secret)
    - `CHECKOUT_SESSION_SECRET` (min 32 bytes random secret)
    - `ALLOWED_ORIGINS` (exact allowlist if direct origins are enabled)
    - `PAYMENT_GATEWAY_MODE` (`stripe` or `mock`)
    - `RATE_LIMIT_MAX_PER_MIN` (configurable for E2E vs production)
- **Strict Mock Isolation Guards (Fail-Closed)**:
  - **Backend**: Allow `PAYMENT_GATEWAY_MODE=mock` **only** when `(APP_ENV == "development" || APP_ENV == "test") && os.Getenv("VERCEL") != "1"`; otherwise `log.Fatal` on startup.
  - **Frontend**: In `frontend/next.config.ts`, fail the build/startup immediately if `NEXT_PUBLIC_E2E_MOCK_STRIPE === "true"` when `process.env.VERCEL === "1" || process.env.APP_ENV === "production"`. Use a literal `process.env.NEXT_PUBLIC_E2E_MOCK_STRIPE === "true"` branch in `PaymentProvider` so production bundles tree-shake `MockCardInputs` out and never call `loadStripe()` in mock mode.
- **PCI-DSS Scope Minimization**:
  - Collect Card Number, Expiration Date, and CVV strictly via **Stripe Split Elements** (`CardNumberElement`, `CardExpiryElement`, `CardCvcElement`) so raw PAN/CVV never touch frontend JS state, Go Fiber memory, logs, or PostgreSQL.
  - Prohibit third-party analytics, session-replay, or DOM-capturing scripts on the checkout route.
  - Store only non-sensitive metadata in PostgreSQL (`id`, `order_id`, `owner_session_hash`, `stripe_payment_intent_id`, `cardholder_name`, `email`, `card_brand`, `card_last4`, `exp_month`, `exp_year`, `amount_minor`, `currency`, `status`, `failure_code`, `last_stripe_event_created_at`, `last_reconciled_at`, `created_at`, `updated_at`).
- **Offline-First Gate vs. Live Credentials Gate**:
  - Complete all code, Go unit tests, `adaptor.FiberApp` contract tests, Docker PostgreSQL integration tests, and `checkout-mock` Playwright E2E tests even if real Stripe Test keys are missing.
  - Report `stripe-test` separately as **PASS / BLOCKED (missing Stripe Test credentials) / FAIL**, listing the exact `.env.local` keys needed if blocked. Do not run live Vercel deploy until local gates pass and user confirms credentials.

---

## 5. Functional & UX Requirements

### 5.1 Payment Web Page (`<html lang="en">`)
Build a responsive, accessible checkout page in English (supporting Thai/Unicode cardholder names and `฿ THB` currency display) showing the server-fetched order summary and 5 inputs:
1. **Cardholder Name** — controlled input validated identically in Zod & Go: NFC-normalized, trimmed, **2–100 Unicode code points** (`[...str].length` in JS, `utf8.RuneCountInString` in Go), allowing `\p{L}`, `\p{M}`, spaces, hyphens, and periods, and requiring at least one `\p{L}` character (rejecting marks-only or punctuation-only strings).
2. **Email** — controlled input validated identically in Zod & Go: trimmed, lowercased, max 254 chars, using an aligned email validation policy/fixture shared across Zod & Go. Passed to Stripe (`receipt_email` and `billing_details.email`) and displayed on the receipt (no custom SMTP server required).
3. **Card Number** — Stripe `CardNumberElement`.
4. **Expiration Date (MM/YY)** — Stripe `CardExpiryElement`.
5. **CVV / CVC** — Stripe `CardCvcElement`.

### 5.2 Split Elements Styling, Accessibility & Recovery UX
- Style iframe internals via Stripe Element `options.style` and Tailwind wrapper borders/focus rings via Element `onFocus`, `onBlur`, and `onChange` (`complete`, `empty`, `error`).
- Provide visible labels/descriptions for each wrapper, preserve `Tab` / `Shift+Tab` focus order across standard inputs and all 3 Stripe iframes, and announce validation errors, `"Verifying payment..."` polling status, and declines via `aria-live="polite"` / `role="alert"`.
- Hold `clientSecret` strictly in in-memory React state (never `localStorage`, `sessionStorage`, or URL). Persist only non-sensitive `orderId` / `transactionId` reference (or re-bootstrap from the `HttpOnly` session cookie) so page refresh recovers status cleanly.
- Use Stripe.js modal 3DS2 flow via `stripe.confirmCardPayment(...)` (no full-page redirect and never place `client_secret` in URLs). If the user refreshes while `status === "requires_action"`, re-bootstrap via the `HttpOnly` cookie and call `POST /api/v1/payments/intents` to re-fetch the live `clientSecret` and resume authentication (`stripe.handleCardAction` / `confirmCardPayment`).
- If a card is declined (`requires_payment_method`), allow immediate retry with the in-memory `clientSecret` (if name/email unchanged) or via `POST /api/v1/payments/intents` (if refreshed or name/email changed, updating the reusable intent and DB/Stripe consistently).

---

## 6. Architecture, Structure & API Contract

### 6.1 Monorepo Structure
```text
.
├── backend/                          # Vercel Project #2 (Root Directory: backend) — Go + Fiber v2
│   ├── api/index.go                  # Sole .go file in api/: package handler, Handler(w, r) via adaptor.FiberApp
│   ├── cmd/
│   │   ├── localserver/main.go       # Local HTTP server + graceful shutdown (avoids Vercel Go auto-detect conflict)
│   │   └── migrate/main.go           # Explicit CLI migration runner using DIRECT_DATABASE_URL
│   ├── internal/
│   │   ├── app/                      # Shared Fiber app factory (used by localserver, api/index.go, and tests)
│   │   ├── auth/                     # HMAC guest checkout cookie signer & ownership verifier
│   │   ├── config/                   # Loads .env.local in dev, OS env in prod; fail-closed mock & TLS guards
│   │   ├── db/                       # Singleton pgxpool manager (retryable mutex lazy-init for serverless)
│   │   ├── domain/                   # CatalogSKU, Order, Payment, WebhookEvent, IdempotencyRecord, state machine
│   │   ├── gateway/                  # PaymentGateway interface + StripeGateway (v81) + MockGateway (dev/test only)
│   │   ├── handler/                  # Fiber handlers (checkout, payments, webhooks, health) & strict DTOs
│   │   ├── middleware/               # CORS, trusted-proxy rate limiter, security headers, request ID, redacting logger
│   │   ├── repository/               # PostgreSQL pgx/v5 queries, atomic reservation & webhook tx
│   │   └── service/                  # Payment orchestration, shared validation, idempotency, webhook & reconciliation
│   ├── migrations/                   # SQL up/down migrations (catalog_skus, orders, payments, idempotency_keys, stripe_webhook_events)
│   ├── vercel.json                   # "$schema", "framework": null, region (e.g. sin1), maxDuration: 30, rewrites -> /api/index
│   ├── .env.example
│   ├── go.mod
│   └── go.sum
├── frontend/                         # Vercel Project #1 (Root Directory: frontend) — Next.js App Router + Tailwind
│   ├── src/
│   │   ├── middleware.ts             # Per-request CSP nonce generation & security headers
│   │   ├── app/                      # Checkout page, layout (<html lang="en">), globals.css
│   │   ├── components/payment/       # CheckoutForm, PaymentProvider, StripeElementsProvider, MockCardInputs, PaymentReceipt, ErrorAlert
│   │   ├── lib/                      # Shared Zod validation, API client, polling backoff helper
│   │   └── types/                    # Canonical API DTO TypeScript types
│   ├── e2e/
│   │   ├── mock/                     # Profile 1: checkout-mock specs & signed webhook fixture helper
│   │   └── stripe/                   # Profile 2: stripe-test real Stripe Split Elements & 3DS specs
│   ├── next.config.ts                # Same-origin /api/v1/* rewrite proxy + NEXT_PUBLIC_E2E_MOCK_STRIPE build guard
│   ├── .env.example
│   └── playwright.config.ts          # Default runs checkout-mock only; stripe-test is explicit opt-in
├── docker-compose.yml                # Local PostgreSQL 16 with healthcheck
├── SECURITY_AUDIT.md                 # Data-flow table, PCI scope reduction evidence, OWASP review & pre-live checklist
├── .gitignore                        # Ignores .env, .env.* with !.env.example exceptions; ignores build & test artifacts
└── README.md                         # Setup, migrations, both E2E profiles, Stripe CLI, GitHub & Vercel Test Mode guide
```

### 6.2 Unified Canonical API Contract
Enforce `Content-Type: application/json` on JSON requests, `DisallowUnknownFields` on client DTOs, Fiber global `BodyLimit: 256 * 1024` (with route-level `<= 16 * 1024` check on payment/session APIs), and `Cache-Control: no-store` on all payment/session responses:

- **`GET /health`**: Short DB ping timeout (`3–5s` to tolerate Neon cold-wake). Returns `200 {"status":"ok"}` or `503 {"status":"unavailable"}` (no internal error strings).
- **`POST /api/v1/checkout/session`**: Accepts `{ "skuId": "sku_demo_thb_19900" }` (optional default SKU). Sets/validates the signed `HttpOnly` guest cookie, creates or returns the session's unpaid `order`, and returns `200`/`201` with `{ orderId, skuId, description, amountMinor, currency, status, activeTransactionId }`.
- **`POST /api/v1/payments/intents`**:
  - Requires `Idempotency-Key` (`8..128` chars) + valid guest session cookie.
  - Body: `{ "orderId": "...", "cardholderName": "...", "email": "..." }`.
  - Responses:
    - `201 Created` / `200 OK` (authorized replay/reusable payable intent): `{ transactionId, orderId, clientSecret, amountMinor, currency, status }` (`clientSecret` non-null only while payable).
    - `400` / `422` structured validation error, `401` / `403` missing or mismatched session owner, `409` order paid / key-payload mismatch / in-flight `creating`, `429` rate limit + `Retry-After`.
- **`GET /api/v1/payments/:id`**:
  - Requires matching guest session owner (`403`/`404` otherwise). Never returns `clientSecret`.
  - Returns allowlisted DTO: `{ transactionId, orderId, status, amountMinor, currency, cardholderName, email, cardBrand, cardLast4, expMonth, expYear, failureMessage, updatedAt }` (`failureMessage` mapped via safe `failure_code` allowlist; card fields nullable until charge details exist — if `cardBrand` or `cardLast4` is temporarily `null`, `PaymentReceipt` renders a safe fallback label such as `"Card payment"` and never `"**** null"`).
  - Bounded Stripe reconciliation fallback (when `PAYMENT_GATEWAY_MODE=stripe`) runs **only** if status is non-terminal, `updated_at` grace period (`> 10s`) has passed, and DB `last_reconciled_at` cooldown (`>= 10–15s`) permits (disabled in `mock` mode so E2E tests verify real webhook delivery).
- **`POST /api/v1/webhooks/stripe`**:
  - Subscribed events: `payment_intent.succeeded`, `payment_intent.payment_failed`, `payment_intent.processing`, `payment_intent.canceled` (return `200` for other event types).
  - Read raw bytes via `c.BodyRaw()` **before** any body-parsing middleware and verify `Stripe-Signature` via `webhook.ConstructEvent` (matching `stripe.APIVersion`).
  - Verify `livemode == false` (Test Mode). If `metadata.app_env` differs from current `APP_ENV`, return `200` (ignored foreign environment) to prevent cross-env retry storms.
  - Lookup payment by `metadata.payment_id` (falling back to `stripe_payment_intent_id`) so in-flight `creating` rows can be backfilled. Verify `currency == "thb"` and (on `payment_intent.succeeded` only) `amount_received == amount_minor`.
  - **Outside DB transaction**: extract card metadata (`brand`, `last4`, `exp_month`, `exp_year`) from `latest_charge.payment_method_details.card`, retrieving the Charge/expanded PaymentIntent if `latest_charge` is an unexpanded ID (transient Stripe fetch failures return `503` for retry).
  - **Inside one DB transaction**: insert `stripe_webhook_events(event_id)` (`ON CONFLICT DO NOTHING` -> if duplicate, commit & return `200`), verify `event.created >= last_stripe_event_created_at`, apply monotonic transition (`succeeded`/`canceled` terminal; `payment_failed` keeps `requires_payment_method` + `failure_code`), update `orders.status = 'paid'` atomically when `succeeded`, commit, and return `200` (`500`/`503` on transient DB failure).

### 6.3 Vercel Go Entrypoint & Neon `pgxpool` Lifecycle
- **`backend/api/index.go`**: Sole `.go` file in `backend/api/`, `package handler`, sets `r.RequestURI = r.URL.String()` before invoking cached `adaptor.FiberApp(app)`, and uses retryable mutex lazy initialization (returning `503` on transient cold-start init error instead of crashing the process).
- **`backend/vercel.json`**: Includes `"$schema": "https://openapi.vercel.sh/vercel.json"`, `"framework": null`, pinned region matching Neon (e.g., `sin1`), `maxDuration: 30`, and `rewrites` (never legacy `routes`) preserving `/health` and `/api/v1/(.*)`.
- **`pgxpool` Config**: Process-scoped singleton with `ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec` (Neon/PgBouncer compatible), `MinConns: 0` (allows Neon scale-to-zero), `MaxConns: 2–4`, `MaxConnIdleTime: 30s`, `MaxConnLifetime: 5m`, and explicit `context.WithTimeout` on all DB & Stripe calls. Run DDL migrations exclusively via `cmd/migrate` over `DIRECT_DATABASE_URL`.

---

## 7. Security Audit & Compliance (`SECURITY_AUDIT.md`)
Audit Backend and Frontend, fix all findings, and document in `SECURITY_AUDIT.md`:
- **PCI-DSS Scope Minimization & Data Flow**: Document data-flow table (iframes vs memory vs DB), retention/PII scope (`cardholder_name`, `email`), and pre-live checklist (SAQ-A eligibility review, PCI-DSS v4.0.1 script inventory/monitoring notes without adding SRI `integrity=` to `js.stripe.com/v3/`, and Stripe Radar velocity rules).
- **Redaction & Secret Hygiene**: Redact `clientSecret`, `DATABASE_URL`, `DIRECT_DATABASE_URL`, Stripe keys, `CHECKOUT_SESSION_SECRET`, raw webhook bodies, `Authorization`/`Cookie`/`Stripe-Signature` headers, and PII from logs and error responses. Verify zero secrets in tracked files.
- **CSP, Headers, CORS & Rate Limiting**:
  - Implement per-request nonce CSP in `frontend/src/middleware.ts` supporting Next.js RSC scripts and Stripe Elements/3DS/Radar (`script-src` with nonce + `https://js.stripe.com` + `https://*.js.stripe.com`, adding `'unsafe-eval'` strictly when `NODE_ENV=development` and keeping strict nonce-only in production `next build`; `style-src 'self' 'unsafe-inline'` for Stripe Elements/Tailwind; `frame-src https://js.stripe.com https://hooks.stripe.com`, `connect-src 'self' https://api.stripe.com https://r.stripe.com https://q.stripe.com https://m.stripe.network`, `frame-ancestors 'none'`, `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`), plus `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, and `HSTS` on HTTPS.
  - Configure Fiber `ProxyHeader: "X-Vercel-Forwarded-For"` + `EnableTrustedProxyCheck` for rate limiting `POST /api/v1/checkout/session`, `POST /api/v1/payments/intents`, and `GET /api/v1/payments/:id`. **Never** place tight IP rate limits on `POST /api/v1/webhooks/stripe`.

---

## 8. Testing & Verification Criteria

### 8.1 Backend Tests (Go)
- **Offline Unit Tests** (mocked Repository & Gateway): shared Unicode/Thai name & email fixtures, `Idempotency-Key` & `409` payload mismatch, session ownership (`401`/`403`), state machine transitions, `latest_charge` expansion fallback, `failure_code` allowlist, and `amount_received` check.
- **Vercel Adapter Contract Tests**: Invoke exported `handler.Handler(w, r)` via `net/http/httptest` with `req.RequestURI = ""` and `req.RequestURI = "/api/index.go"` (while `req.URL.Path = "/api/v1/..."`), testing `/health`, `/api/v1/payments/intents`, and `/api/v1/webhooks/stripe` using a cryptographically signed raw JSON payload with original whitespace and matching `stripe.APIVersion`.
- **Real PostgreSQL Integration Tests** (gated cleanly on `TEST_DATABASE_URL` — never silently skipped behind build tags when running `go test`, using isolated test DB / unique orders per test): concurrent `POST /intents` on same order, crash recovery (`creating` lease & `>= 20h` path), duplicate/out-of-order webhooks, and simulated DB rollback before commit.
- **Command**: `go test -v -race -coverpkg=./internal/service,./internal/handler,./internal/app -cover ./...` (require `>= 80%` statement coverage on `internal/service` and `internal/handler`; note `CGO_ENABLED=1` + `gcc` requirement for `-race` on Windows).

### 8.2 Frontend Playwright E2E Tests (Two Profiles)
- Configure `playwright.config.ts` with cross-platform `webServer` orchestration so bare `npx playwright test` runs **`checkout-mock` only** by default; `stripe-test` runs only via `--project=stripe-test`. Use an isolated order per test (`POST /api/v1/checkout/session`):
  - **Profile A — `checkout-mock` (Mandatory Offline/CI Gate)**:
    - Runs Next.js (`NEXT_PUBLIC_E2E_MOCK_STRIPE=true`) + real Go Fiber (`PAYMENT_GATEWAY_MODE=mock`) + real PostgreSQL (`STRIPE_WEBHOOK_SECRET` shared via `webServer.env`), with signed webhook fixture stamped with `stripe.APIVersion` and `metadata.app_env`, and `MockGateway` implementing unexpanded `latest_charge` (`ch_mock_...`) lookup for parity with `StripeGateway`.
    - Covers: validation errors & Thai names, accessibility announcements (`role="alert"` / `aria-live` / keyboard focus), happy path (polls `"Verifying payment..."` -> signed webhook committed -> renders `PaymentReceipt` with `**** 4242` and `฿199.00`), decline -> retry on same intent, double-submit + refresh recovery (assert only 1 payment row in API/DB), cross-session isolation (`403`/`404`), and **security assertions** confirming PAN, CVV, expiry, and `clientSecret` never appear in `localStorage`, `sessionStorage`, URL, `console` logs, or outgoing backend network payloads.
  - **Profile B — `stripe-test` (Live Stripe Sandbox Gate)**:
    - Runs with `NEXT_PUBLIC_E2E_MOCK_STRIPE=false`, `PAYMENT_GATEWAY_MODE=stripe`, and `stripe listen --api-version <v81_version> --forward-to ...`.
    - Drives real cross-origin Stripe Split Elements via `frameLocator` for happy path (`4242 4242 4242 4242`), declined card (`4000 0000 0000 0002`), 3DS challenge (`4000 0027 6000 3184`), canceled 3DS -> retry, and refresh during polling.

---

## 9. Phased Delivery Workflow & Exit Gates

1. **Phase 1 — Git Inspection & Scaffolding**
   - Check `git rev-parse --is-inside-work-tree`, branch, and `git status` first; run `git init -b main` only if not already in a Git repo.
   - Create `.gitignore` blocking `.env` and `.env.*` with `!.env.example`, `!backend/.env.example`, and `!frontend/.env.example`. Verify via `git check-ignore` that `.env.local` is ignored and `.env.example` files are trackable.
   - Scaffold `backend/` and `frontend/` with pinned dependencies and `.env.example` files.
   - **Exit Gate**: `git check-ignore -v backend/.env.local frontend/.env.local` matches; `backend/.env.example` and `frontend/.env.example` are unignored.
2. **Phase 2 — Database, Backend & Go Tests**
   - Start PostgreSQL 16 via `docker-compose.yml`, run migrations via `cmd/migrate` (`DIRECT_DATABASE_URL`), implement all Fiber layers, and run the full Go test command.
   - **Exit Gate**: `cmd/migrate` succeeds; `go test -v -race -coverpkg=./internal/service,./internal/handler,./internal/app -cover ./...` exits `0` with `>= 80%` coverage on `service` and `handler`.
3. **Phase 3 — Frontend & `checkout-mock` E2E Gate**
   - Build Next.js + Tailwind + Split Elements UI, `middleware.ts` CSP, and `next.config.ts` proxy + build guard; verify production build (`next build`) passes with `NEXT_PUBLIC_E2E_MOCK_STRIPE=false` and fails cleanly when `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` + `VERCEL=1`.
   - **Exit Gate**: `npx playwright test` (`checkout-mock`) exits `0`.
4. **Phase 4 — Security Audit**
   - Review all code against Section 7, verify mock guards & secret redaction (`git grep` check), and write `SECURITY_AUDIT.md`.
   - **Exit Gate**: Zero untracked secrets or unmitigated High/Critical findings in `SECURITY_AUDIT.md`.
5. **Phase 5 — `stripe-test` Live Sandbox Gate**
   - If Stripe Test keys (`pk_test_...`, `sk_test_...`, CLI `whsec_...`) exist in `.env.local`, start local stack + `stripe listen` (pinned API version) and run `npx playwright test --project=stripe-test`.
   - If keys are missing, mark this gate `BLOCKED (missing Stripe Test credentials)` with exact `.env.local` instructions and proceed to Phase 6 config/docs (do not deploy live until unblocked/authorized).
6. **Phase 6 — Scoped Git Commits & Vercel Deployment Setup (Stripe Test Mode)**
   - Stage only task-scoped files, commit cleanly on the active branch, and provide exact `git remote add` / `git push` commands based on current repo state.
   - Prepare and document **Vercel deployment using Stripe Test Mode** (two Vercel projects `frontend` and `backend` with Root Directory / Ignored Build Step hygiene so unrelated changes do not trigger extra builds, `cmd/migrate` on Neon `DIRECT_DATABASE_URL`, Vercel `Secret` env vars, region co-location, `frontend` redeploy after `NEXT_PUBLIC_*` changes, Vercel Deployment Protection configuration for the webhook endpoint, and Stripe Dashboard Test Mode webhook registration).
   - **Post-Deploy Smoke Test Matrix** (run once live deployment is authorized):
     1. `GET https://<backend>/health` -> `200` (allow 1 retry for Neon cold wake).
     2. `GET https://<backend>/api/v1/nonexistent` -> Fiber JSON `404` (proves `vercel.json` rewrite + `r.RequestURI`).
     3. `POST https://<backend>/api/v1/webhooks/stripe` with invalid signature -> `400` (proves not blocked by `401` Deployment Protection).
     4. `POST https://<frontend>/api/v1/checkout/session` -> `200`/`201` with `HttpOnly` cookie and `Cache-Control: no-store`.
     5. Inspect response headers (`Content-Security-Policy`, `Strict-Transport-Security`, `X-Content-Type-Options`).
     6. Complete a real Stripe Test Mode checkout (`4242...`) on `https://<frontend>` (testing Split Elements + CSP + 3DS on `4000 0027 6000 3184`) and confirm webhook `200` in Stripe Dashboard + `PaymentReceipt` rendered.
