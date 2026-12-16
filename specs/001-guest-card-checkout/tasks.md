---
description: "Phased implementation task list with Exit Gates for Guest Card Checkout (THB)"
---

# Tasks: Guest Card Checkout (THB)

**Input**: Design documents from `specs/001-guest-card-checkout/`

**Prerequisites**: [plan.md](./plan.md) (required), [spec.md](./spec.md) (required), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/api-contract.md](./contracts/api-contract.md), [contracts/openapi.yaml](./contracts/openapi.yaml), [quickstart.md](./quickstart.md)

**Tests**: Required by Constitution Principle VII and `plan.md` — Go unit tests, Vercel `handler.Handler(w, r)` adapter contract tests, real PostgreSQL integration tests, and two-profile Playwright E2E tests (`checkout-mock` default + `stripe-test` opt-in).

**Organization**: Structured into the 6 ordered delivery Phases (with mandatory Exit Gates) while tagging every feature task with its User Story (`[US1]`–`[US5]`) so each story remains independently traceable and verifiable.

## Format: `[ID] [P?] [Story?] Description with exact file path`

- **[P]**: Parallelizable task (distinct files, no dependency on incomplete tasks)
- **[Story]**: User Story traceability (`[US1]` Core Checkout & Receipt, `[US2]` In-Page 3DS & Decline Retry, `[US3]` Duplicate Prevention & Refresh Recovery, `[US4]` Guest Session Isolation, `[US5]` Accessible Validated Light/Dark UI, `[US6]` Admin Inspection & Safe Test-Data Reset)
- Setup (Phase 1), shared infrastructure, and cross-cutting audit/deploy tasks (Phases 4–6) omit `[Story]` labels.

---

## Phase 1: Git Inspection, `.gitignore` & Monorepo Scaffolding

**Purpose**: Verify Git repository state, enforce secret-safe `.gitignore` rules, and scaffold the `backend/` (Go Fiber v2) and `frontend/` (Next.js App Router + Tailwind CSS) monorepo with pinned dependencies.

- [X] T001 Inspect repository state (`git rev-parse --is-inside-work-tree`, current branch, `git status`) and initialize `git init -b main` only if not already inside a Git repository at repository root `.git/`
- [X] T002 Create secret-safe `.gitignore` blocking `.env` and `.env.*` while whitelisting `!.env.example`, `!backend/.env.example`, and `!frontend/.env.example`, plus build/test artifacts in `.gitignore`
- [X] T003 [P] Scaffold Go backend module (`go 1.24`, pinned `github.com/gofiber/fiber/v2`, `github.com/stripe/stripe-go/v81`, `github.com/jackc/pgx/v5`, `golang.org/x/text`) and directory skeleton in `backend/go.mod` and `backend/go.sum`
- [X] T004 [P] Scaffold Next.js App Router TypeScript + Tailwind CSS frontend (`next`, `react`, `tailwindcss`, `@stripe/stripe-js`, `@stripe/react-stripe-js`, `zod`, `@playwright/test`) with pinned lockfile in `frontend/package.json` and `frontend/pnpm-lock.yaml`
- [X] T005 [P] Create backend environment placeholder template (`APP_ENV`, `PORT`, `DATABASE_URL`, `DIRECT_DATABASE_URL`, `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `CHECKOUT_SESSION_SECRET`, `ADMIN_PASSWORD`, `ALLOWED_ORIGINS`, `PAYMENT_GATEWAY_MODE`, `RATE_LIMIT_MAX_PER_MIN`) in `backend/.env.example`
- [X] T006 [P] Create frontend environment placeholder template (`NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY`, `NEXT_PUBLIC_E2E_MOCK_STRIPE`, `BACKEND_API_ORIGIN`) in `frontend/.env.example`
- [X] T007 [P] Create local PostgreSQL 16 Docker Compose service with healthcheck and isolated test database bootstrap in `docker-compose.yml`

**Phase 1 Exit Gate**:
- `git check-ignore -v backend/.env.local frontend/.env.local` matches `.gitignore` rules.
- `git check-ignore backend/.env.example frontend/.env.example` exits non-zero (unignored / trackable).
- `backend/go.mod` and `frontend/package.json` resolve cleanly.

---

## Phase 2: Database, Go Fiber Backend & Backend Test Suite

**Purpose**: Stand up PostgreSQL 16, apply SQL migrations and ≥ 100 THB catalog SKUs, implement all Go Fiber layers (including Vercel Go Serverless entrypoint), and pass unit, Vercel adapter contract, and real PostgreSQL integration tests.

**⚠️ CRITICAL**: Must pass Phase 2 Exit Gate before starting Frontend integration in Phase 3.

### Database Migrations & Core Backend Foundation

- [X] T008 Create SQL up/down migrations enforcing all schema tables, `CHECK` constraints, `idx_payments_one_active_or_paid_per_order` partial unique index, and `UNIQUE(stripe_payment_intent_id)` per `data-model.md` (`catalog_skus.id`, `catalog_skus.name`, `catalog_skus.category`, `catalog_skus.description`, `catalog_skus.amount_minor`, `catalog_skus.currency`, `catalog_skus.is_active`, `catalog_skus.created_at`; `orders.id`, `orders.owner_session_hash`, `orders.sku_id`, `orders.item_name`, `orders.amount_minor`, `orders.currency`, `orders.status`, `orders.created_at`, `orders.updated_at`; `payments.id`, `payments.order_id`, `payments.owner_session_hash`, `payments.stripe_payment_intent_id`, `payments.cardholder_name`, `payments.email`, `payments.card_brand`, `payments.card_last4`, `payments.exp_month`, `payments.exp_year`, `payments.amount_minor`, `payments.currency`, `payments.status`, `payments.failure_code`, `payments.last_stripe_event_created_at`, `payments.last_reconciled_at`, `payments.created_at`, `payments.updated_at`; `idempotency_keys.owner_session_hash`, `idempotency_keys.idempotency_key`, `idempotency_keys.request_hash`, `idempotency_keys.payment_id`, `idempotency_keys.status`, `idempotency_keys.created_at`, `idempotency_keys.updated_at`; `stripe_webhook_events.event_id`, `stripe_webhook_events.event_type`, `stripe_webhook_events.payment_id`, `stripe_webhook_events.stripe_created_at`, `stripe_webhook_events.processed_at`) in `backend/migrations/001_init_schema.up.sql` and `backend/migrations/001_init_schema.down.sql`
- [X] T009 Create deterministic seed migration inserting 120 sample THB SKUs (`1000..19900` satang across categories, including `sku_demo_thb_19900`) per `data-model.md` (`catalog_skus.id`, `catalog_skus.name`, `catalog_skus.category`, `catalog_skus.description`, `catalog_skus.amount_minor`, `catalog_skus.currency`, `catalog_skus.is_active`) in `backend/migrations/002_seed_catalog_skus.up.sql` and `backend/migrations/002_seed_catalog_skus.down.sql`
- [X] T010 Implement explicit CLI migration runner over unpooled `DIRECT_DATABASE_URL` (never invoked on serverless cold start) in `backend/cmd/migrate/main.go`
- [X] T011 [P] Implement environment loader (`.env.local` in dev, OS env in prod), optional `PORT` when `VERCEL=1`, mandatory TLS enforcement on `VERCEL=1`/`APP_ENV=production`, `CHECKOUT_SESSION_SECRET` ≥ 32 bytes validation, `ADMIN_PASSWORD` loading with fail-closed `CanClearTestData()` guard (`APP_ENV != "production"` and `!strings.HasPrefix(STRIPE_SECRET_KEY, "sk_live_")`), and fail-closed `PAYMENT_GATEWAY_MODE=mock` allowlist guard (`(development|test) && VERCEL != 1`) in `backend/internal/config/config.go`
- [X] T012 [P] Implement process-scoped `pgxpool` singleton with retryable mutex lazy-init, `pgx.QueryExecModeExec`, `MinConns: 0`, `MaxConns: 2–4`, `MaxConnIdleTime: 30s`, `MaxConnLifetime: 5m`, and bounded ping timeout (`3–5s`) in `backend/internal/db/pool.go`
- [X] T013 [P] Define domain entities, canonical 7-state Payment State Machine (`creating`, `requires_payment_method`, `requires_action`, `processing`, `succeeded`, `canceled`, `failed`), Order states (`unpaid`, `paid`), safe `failure_code` → `failureMessage` allowlist, and Repository/Gateway interfaces per `data-model.md` (`orders.status`, `payments.status`, `payments.failure_code`) in `backend/internal/domain/models.go` and `backend/internal/domain/interfaces.go`
- [X] T014 [P] [US4] Implement HMAC-SHA256 guest checkout session cookie signer/verifier (`HttpOnly`, `SameSite=Lax`, `Secure` on HTTPS, 24h TTL, `hmac.Equal`, SHA-256 `owner_session_hash` derivation) plus domain-separated Admin session cookie (`flow_admin_session`, 8h TTL) and constant-time `ADMIN_PASSWORD` verifier per `data-model.md` (`orders.owner_session_hash`, `payments.owner_session_hash`, `idempotency_keys.owner_session_hash`) in `backend/internal/auth/session.go`
- [X] T015 [P] Implement middleware stack: redacting structured logger (scrubbing `clientSecret`, DB URLs, keys, headers, raw webhook bodies, PII), security headers, `Origin`/`Referer` verification on browser `POST`s, `16KB` payment/session route body limiter, and trusted-proxy (`X-Vercel-Forwarded-For`) rate limiter (excluding `/api/v1/webhooks/stripe`) in `backend/internal/middleware/middleware.go`

### Domain Services, Gateways, Repositories & Handlers (Mapped to User Stories)

- [X] T016 [P] [US1] Implement `StripeGateway` (`github.com/stripe/stripe-go/v81`, aligned `stripe.APIVersion`, card-only automatic capture, `metadata.payment_id`/`order_id`/`app_env`, live `PaymentIntents.Get` for `clientSecret` replay, `PaymentIntents.Search` for `>= 20h` reconciliation, and unexpanded `latest_charge` retrieval) in `backend/internal/gateway/stripe_gateway.go`
- [X] T017 [P] [US1] Implement dev/test-only `MockGateway` (supporting approved, declined, 3DS, and unexpanded `ch_mock_...` `latest_charge` lookup for unit & `checkout-mock` E2E parity) in `backend/internal/gateway/mock_gateway.go`
- [X] T018 [US1] Implement PostgreSQL `pgx/v5` repository for `catalog_skus` search/filter, `orders` create/switch/lock (`SELECT ... FOR UPDATE`), atomic `creating` reservation, `idempotency_keys` lookup/insert, and atomic `stripe_webhook_events` + `payments` + `orders.status = 'paid'` transaction per `data-model.md` (`catalog_skus.id`, `catalog_skus.amount_minor`, `orders.id`, `orders.owner_session_hash`, `orders.status`, `payments.id`, `payments.order_id`, `payments.status`, `idempotency_keys.idempotency_key`, `stripe_webhook_events.event_id`) in `backend/internal/repository/postgres_repo.go`
- [X] T019 [P] [US5] Implement shared Go input validator (NFC-normalized trimmed Cardholder Name 2–100 Unicode code points with ≥ 1 `\p{L}`, lowercased Email ≤ 254 chars, `Idempotency-Key` 8–128 chars) per `data-model.md` (`payments.cardholder_name`, `payments.email`, `idempotency_keys.idempotency_key`) in `backend/internal/service/validation.go`
- [X] T020 [US1] Implement catalog browsing (`GET /api/v1/catalog/skus`) and guest checkout session bootstrap / item switch / `"Start New Order"` service (`POST /api/v1/checkout/session`) per `contracts/api-contract.md` and `data-model.md` (`orders.sku_id`, `orders.amount_minor`, `orders.status`) in `backend/internal/service/checkout_service.go`
- [X] T021 [US3] Implement DB-first payment intent reservation, `Idempotency-Key` normalized payload hash verification (`409` on mismatch/in-flight), live `clientSecret` replay re-fetch (never stored in DB), stale `creating` lease (`15–30s`) + `<20h`/`>=20h` reconciliation, and bounded DB-cooled `GET` reconciliation fallback (disabled in `mock` mode) per `data-model.md` (`payments.status`, `payments.last_reconciled_at`, `idempotency_keys.request_hash`, `idempotency_keys.status`) in `backend/internal/service/payment_service.go`
- [X] T022 [US2] Implement Stripe webhook processor (`c.BodyRaw()` signature check via `webhook.ConstructEvent`, `livemode == false`, `metadata.app_env` foreign-env `200` ignore, `metadata.payment_id` primary lookup, `amount_received == amount_minor` check on `succeeded`, external `latest_charge` fetch outside DB tx, `last_stripe_event_created_at` monotonic guard, `payment_failed` preserving `requires_payment_method` + allowlisted `failure_code`, atomic `orders.status = 'paid'` commit) per `data-model.md` (`payments.last_stripe_event_created_at`, `payments.card_brand`, `payments.card_last4`, `payments.exp_month`, `payments.exp_year`, `stripe_webhook_events.event_id`, `stripe_webhook_events.stripe_created_at`) in `backend/internal/service/webhook_service.go`
- [X] T023 [US1] Implement Fiber HTTP handlers (`GET /health`, `GET /api/v1/catalog/skus`, `POST /api/v1/checkout/session`, `POST /api/v1/payments/intents`, `GET /api/v1/payments/:id` omitting `expMonth`/`expYear` and `clientSecret`, `POST /api/v1/webhooks/stripe`) with `DisallowUnknownFields`, `Content-Type: application/json`, and `Cache-Control: no-store` per `contracts/api-contract.md` in `backend/internal/handler/handlers.go`
- [X] T051 [US6] Implement Admin inspection queries (`orders`, allowlisted `payments` without expiry/secrets, `stripe_webhook_events`) and atomic FK-safe test-data reset (`stripe_webhook_events`, `idempotency_keys`, `payments`, `orders`, preserving `catalog_skus`) in `backend/internal/repository/postgres_repo.go`, admin service (`CanClearTestData()` fail-closed guard + `"CLEAR_TEST_DATA"` check) in `backend/internal/service/admin_service.go`, and Fiber handlers (`POST /api/v1/admin/login`, `POST /api/v1/admin/logout`, `GET /api/v1/admin/overview`, `POST /api/v1/admin/clear-test-data` with `Cache-Control: no-store` and `Origin` check) in `backend/internal/handler/admin_handler.go`
- [X] T024 Build shared Fiber app factory (`BodyLimit: 256 * 1024`, `ProxyHeader: "X-Vercel-Forwarded-For"`, `EnableTrustedProxyCheck`) in `backend/internal/app/app.go`, local server entrypoint with graceful shutdown in `backend/cmd/localserver/main.go`, and sole Vercel serverless handler (`package handler`, retryable mutex lazy-init, `r.RequestURI = r.URL.String()`) in `backend/api/index.go`

### Backend Tests (Unit, Adapter Contract & Real PostgreSQL Integration)

- [X] T025 [P] [US5] Write Go unit tests for shared Unicode/Thai name & email validation, `failure_code` allowlist, `Idempotency-Key` bounds, and unknown JSON field / 16KB body-limit rejection in `backend/internal/service/validation_test.go`
- [X] T026 [P] [US2] Write Go unit tests for payment reservation, `clientSecret` live replay, stale `creating` lease (`<20h`/`>=20h`), `latest_charge` expansion fallback, monotonic webhook transitions (`payment_failed` keeping `requires_payment_method`, late failure ignored after `succeeded`), foreign `app_env` ignore, and `amount_received` check in `backend/internal/service/payment_webhook_test.go`
- [X] T027 [P] [US4] Write Go handler & Vercel `handler.Handler(w, r)` `net/http/httptest` contract tests simulating `req.RequestURI = ""` and `req.RequestURI = "/api/index.go"` across `/health`, `/api/v1/catalog/skus`, `/api/v1/checkout/session`, `/api/v1/payments/intents`, cross-session `403`/`404` on `/api/v1/payments/:id` (verifying zero `clientSecret` and zero card expiry fields), and `/api/v1/webhooks/stripe` with cryptographically signed raw JSON preserving whitespace in `backend/internal/app/adapter_contract_test.go`
- [X] T028 [US3] Write real PostgreSQL integration tests (gated cleanly on `TEST_DATABASE_URL`, isolated per-test orders) proving concurrent `POST /intents` enforces 1 active/paid payment per order, `Idempotency-Key` payload mismatch returns `409`, duplicate `event.id` & out-of-order webhooks are atomic/monotonic, and DB failure before commit rolls back cleanly in `backend/internal/repository/postgres_integration_test.go`
- [X] T052 [P] [US6] Write Go unit & handler tests for Admin login/logout (`ADMIN_PASSWORD` constant-time check, `503` when unset, `401` on wrong password/unauthenticated overview, zero PAN/CVV/expiry/`clientSecret` in overview DTO, `403` fail-closed block on `clear-test-data` when `APP_ENV=production` or `sk_live_`, and atomic clear preserving `catalog_skus` in test mode) in `backend/internal/service/admin_service_test.go`

**Phase 2 Exit Gate**:
- `docker compose up -d postgres` healthy and `go run ./cmd/migrate` applies both migrations cleanly (≥ 100 SKUs seeded).
- `go test -v -race -coverpkg=./internal/service,./internal/handler,./internal/app -cover ./...` (with `CGO_ENABLED=1` and `gcc` in `PATH`) exits `0` with `>= 80%` statement coverage on `internal/service` and `internal/handler`.

---

## Phase 3: Next.js Frontend, Stripe Split Elements, CSP & Playwright `checkout-mock` E2E Gate

**Purpose**: Build the responsive Light/Dark checkout UI with ≥ 100-item catalog selector, Stripe Split Elements, per-request nonce CSP, Same-Origin proxy + fail-closed frontend mock build guard, and pass the default offline `checkout-mock` Playwright E2E suite.

### Next.js Proxy, Security Headers & Shared Frontend Lib

- [X] T029 Configure Same-Origin `/api/v1/:path*` (and `/health`) rewrite proxy to `BACKEND_API_ORIGIN` plus build-time fail-closed guard rejecting `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` when `VERCEL=1` or `APP_ENV=production` in `frontend/next.config.ts`
- [X] T030 [P] Implement per-request nonce CSP middleware (`script-src` with nonce + Stripe domains + dev-only `'unsafe-eval'`, `style-src 'self' 'unsafe-inline'`, `frame-src` for Stripe Elements & `hooks.stripe.com`, `connect-src` for Stripe API & Radar `r/q.stripe.com` & `m.stripe.network`, `frame-ancestors 'none'`, `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`, `HSTS` on HTTPS, no SRI on `js.stripe.com/v3/`) in `frontend/src/middleware.ts`
- [X] T031 [P] [US5] Define semantic Light/Dark CSS variable theme tokens (`--background`, `--surface`, `--foreground`, `--muted`, `--border`, `--primary`, `--success`, `--danger`) responding to `prefers-color-scheme` and map to Tailwind in `frontend/src/app/globals.css` and root layout `<html lang="en">` in `frontend/src/app/layout.tsx`
- [X] T032 [P] [US5] Define canonical API DTO types in `frontend/src/types/payment.ts` and shared Zod validation (Unicode/Thai code-point name 2–100 chars with ≥ 1 `\p{L}`, lowercased email ≤ 254 chars) aligned with `data-model.md` (`payments.cardholder_name`, `payments.email`) in `frontend/src/lib/validation.ts`
- [X] T033 [P] [US1] Implement same-origin API client (with `Idempotency-Key` generator and `credentials: "same-origin"`) in `frontend/src/lib/api-client.ts` and bounded exponential backoff poller across all non-terminal states in `frontend/src/lib/polling.ts`

### Checkout UI Components (Mapped to User Stories)

- [X] T034 [P] [US1] Implement searchable/filterable catalog selector for ≥ 100 server-priced THB items (`฿10.00–฿199.00`) in `frontend/src/components/payment/CatalogSelector.tsx`
- [X] T035 [P] [US5] Implement accessible `ErrorAlert` (`role="alert"`, `aria-live="polite"`) in `frontend/src/components/payment/ErrorAlert.tsx` and server-confirmed `PaymentReceipt` (displaying transaction ID, THB amount, full name & email, card brand, `**** 4242` or `"Card payment"` fallback, omitting card expiration date per FR-014, and `"Start New Order"` button per FR-017) in `frontend/src/components/payment/PaymentReceipt.tsx`
- [X] T036 [P] [US1] Implement `StripeElementsProvider` (syncing `options.style` colors dynamically to Light/Dark mode) in `frontend/src/components/payment/StripeElementsProvider.tsx`, test-only `MockCardInputs` in `frontend/src/components/payment/MockCardInputs.tsx`, and literal `process.env.NEXT_PUBLIC_E2E_MOCK_STRIPE === "true"` `PaymentProvider` adapter (tree-shaking `MockCardInputs` from production and skipping `loadStripe()` in mock mode) in `frontend/src/components/payment/PaymentProvider.tsx`
- [X] T037 [US1] Implement `CheckoutForm` with 5 inputs (Cardholder Name, Email, `CardNumberElement`, `CardExpiryElement`, `CardCvcElement`), inline validation, sequential keyboard `Tab` order, in-memory-only `clientSecret`, Stripe.js modal 3DS2 (`confirmCardPayment` / `handleCardAction` on refresh), decline retry on existing intent, `"Verifying payment..."` polling, timeout notice `"Payment is still being verified"` + `"Check Status Again"` button, and double-submit lock in `frontend/src/components/payment/CheckoutForm.tsx`
- [X] T038 [US1] Assemble Guest Checkout page bootstrapping `/api/v1/checkout/session` (recovering active order/payment state on refresh) and connecting `CatalogSelector`, `CheckoutForm`, and `PaymentReceipt` in `frontend/src/app/page.tsx`
- [X] T053 [P] [US6] Implement password-protected Admin Dashboard (`AdminDashboard` with login form, summary metrics, searchable/filterable Orders, Payments [masked `brand` + `**** 4242`, no expiry], and Webhook Events tables, Light/Dark theme tokens, Sign Out, and test-mode-only `"Clear Test Data"` confirmation dialog) in `frontend/src/components/admin/AdminDashboard.tsx` and route `frontend/src/app/admin/page.tsx`

### Playwright E2E Configuration & Profile A (`checkout-mock`)

- [X] T039 Configure cross-platform `playwright.config.ts` (`webServer` orchestration for Go backend + Next.js, shared test webhook secret via `webServer.env`, default `npx playwright test` running `checkout-mock` only, `stripe-test` as explicit opt-in project) in `frontend/playwright.config.ts`
- [X] T040 [P] [US1] Create signed Stripe webhook fixture helper stamped with `stripe.APIVersion` and `metadata.app_env` in `frontend/e2e/mock/webhook-helper.ts`
- [X] T041 [US1] Write `checkout-mock` Playwright E2E tests covering: 100+ SKU search/filter (`฿10.00–฿199.00`), Thai/Unicode & invalid input validation, keyboard `Tab` order & `aria-live`, Light/Dark mode contrast, happy path polling → signed webhook → receipt (no expiry + `"Start New Order"`), verification timeout (`"Payment is still being verified"` + `"Check Status Again"`), decline → retry on same order, double-submit + refresh recovery (single payment in DB/API), cross-session `403`/`404` isolation, and zero PAN/CVV/expiry/`clientSecret` leaks in `localStorage`, `sessionStorage`, URL, console, or outgoing backend network requests, and zero unexpected third-party script requests outside `'self'` and `js.stripe.com` (`FR-006`) in `frontend/e2e/mock/checkout.spec.ts`
- [X] T054 [US6] Add Playwright `checkout-mock` E2E specs for `/admin` verifying unauthenticated redirect/login gate, login with `ADMIN_PASSWORD`, inspection of created orders/payments/webhooks (no PAN/CVV/expiry), `"Clear Test Data"` clearing transactions while preserving the 100+ catalog SKUs, and sign-out in `frontend/e2e/mock/admin.spec.ts`

**Phase 3 Exit Gate**:
- `pnpm build` in `frontend/` succeeds with `NEXT_PUBLIC_E2E_MOCK_STRIPE=false` and fails immediately when `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` + `VERCEL=1`.
- `npx playwright test` (`checkout-mock` default) exits `0` with all specs passing.

---

## Phase 4: Security Audit & `SECURITY_AUDIT.md`

**Purpose**: Perform a full backend + frontend security review against Constitution Principles I–VI, verify zero leaked secrets and fail-closed mock isolation, remediate any findings, and publish `SECURITY_AUDIT.md`.

- [X] T042 Audit backend & frontend code for secret leakage (`git grep` for `sk_test_`, `sk_live_`, `whsec_`, `ADMIN_PASSWORD`, DB credentials, hardcoded secrets), log redaction completeness (including admin passwords/cookies), SQL parameterization, `DisallowUnknownFields`, CSP directives, `Cache-Control: no-store`, and fail-closed mock & production clear-data guards across `backend/` and `frontend/`
- [X] T043 Remediate any Critical/High/Medium security findings discovered in T042 and re-run Go tests and `checkout-mock` Playwright E2E to confirm zero regressions across `backend/` and `frontend/`
- [X] T044 Author comprehensive `SECURITY_AUDIT.md` documenting PCI-DSS scope-minimization data-flow table (Stripe iframes vs in-memory vs PostgreSQL), PII retention/minimization policy, OWASP Top 10 & CSP/CORS/rate-limit verification evidence, and pre-live checklist (SAQ-A eligibility, PCI-DSS v4.0.1 script inventory without SRI on `js.stripe.com/v3/`, Stripe Radar rules) in `SECURITY_AUDIT.md`

**Phase 4 Exit Gate**:
- Zero untracked secrets in repository worktree and zero unmitigated High/Critical findings in `SECURITY_AUDIT.md`.

---

## Phase 5: Playwright `stripe-test` Live Sandbox Gate

**Purpose**: Write and run live Stripe Test Mode E2E verification against real Stripe Split Elements (`frameLocator`) and `stripe listen` webhook forwarding (or report `BLOCKED` cleanly with exact `.env.local` setup instructions if Stripe Test keys are not yet configured).

- [X] T045 [P] [US2] Write `stripe-test` Playwright E2E suite driving real cross-origin Stripe Split Elements via `frameLocator` for approved card (`4242 4242 4242 4242`), declined card (`4000 0000 0000 0002`), 3DS2 challenge (`4000 0027 6000 3184`), canceled 3DS → retry, and mid-poll refresh recovery in `frontend/e2e/stripe/stripe-sandbox.spec.ts`
- [X] T046 Execute `stripe-test` live sandbox gate if `pk_test_...`, `sk_test_...`, and `stripe listen --api-version <v81_version>` CLI `whsec_...` are configured in `.env.local`; otherwise record gate status as `BLOCKED (missing Stripe Test credentials)` with exact `.env.local` instructions in `specs/001-guest-card-checkout/quickstart.md`

**Phase 5 Exit Gate**:
- `npx playwright test --project=stripe-test` exits `0` (**PASS**), OR gate is explicitly reported as **BLOCKED (missing Stripe Test credentials)** with exact setup steps (never falsely marked passed).

---

## Phase 6: Scoped Git Commits, GitHub Push & Vercel Test Mode Setup

**Purpose**: Finalize Vercel deployment configuration for both projects, write root documentation with Post-Deploy Smoke Test Matrix, create clean scoped Git commits ready for GitHub, and execute live Vercel Test Mode deployment only after local gates pass and user confirms credentials.

- [X] T047 [P] Finalize `backend/vercel.json` (`"$schema": "https://openapi.vercel.sh/vercel.json"`, `"framework": null`, `regions: ["sin1"]`, `maxDuration: 30`, `rewrites` preserving `/health` and `/api/v1/(.*)` to `/api/index`) in `backend/vercel.json`
- [X] T048 [P] Author root `README.md` covering local setup, Docker PostgreSQL + `cmd/migrate`, Go test & Playwright (`checkout-mock` / `stripe-test`) commands, GitHub push workflow, two-project Vercel Test Mode configuration (Root Directories, Ignored Build Step hygiene, Neon `DATABASE_URL` vs `DIRECT_DATABASE_URL`, Vercel `Secret` env vars, Deployment Protection for webhooks, Stripe Dashboard Test Mode webhook registration), and the 6-step Post-Deploy Smoke Test Matrix in `README.md`
- [X] T049 Stage only task-scoped files (verifying `.env.local` is excluded via `git status --ignored`), create clean conventional Git commits on the active branch, and output exact `git remote add` / `git push` commands based on current repository state at repository root `.git/`
- [X] T050 Once user confirms Neon + Stripe Test Mode + Vercel credentials, execute Neon `cmd/migrate`, deploy `backend` and `frontend` Vercel projects (Stripe Test Mode), and verify all 6 steps of the Post-Deploy Smoke Test Matrix in `specs/001-guest-card-checkout/quickstart.md`

### Phase 7: PDF Receipt, Signed Download Link & Receipt Email Delivery (`US7`)

- [X] T055 [US7] Add domain-separated HMAC-SHA256 signed receipt download token (`GenerateReceiptToken` / `VerifyReceiptToken`, 7-day TTL, `hmac.Equal`) in `backend/internal/auth/session.go` and optional email/public URL config (`APP_PUBLIC_URL`, `RESEND_API_KEY`, `RECEIPT_FROM_EMAIL`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`) in `backend/internal/config/config.go` and `backend/.env.example`
- [X] T056 [P] [US7] Implement zero-dependency pure-Go PDF 1.4 receipt generator (`GenerateReceiptPDF`, strictly omitting PAN/CVV/expiry/secrets) in `backend/internal/receipt/pdf.go` and outbound receipt email sender (Resend HTTP API + SMTP + preview fallback) in `backend/internal/mailer/mailer.go`
- [X] T057 [US7] Expose `GET /api/v1/payments/:id/receipt`, `GET /api/v1/payments/:id/receipt.pdf`, and `POST /api/v1/payments/:id/receipt/email` in `backend/internal/handler/handlers.go` and `backend/internal/app/app.go` plus unit/contract tests in `backend/internal/app/adapter_contract_test.go`
- [X] T058 [US7] Add `"Print / Save PDF"` (`@media print` styling), `"Download PDF"`, and `"Email Receipt"` (with copyable/clickable signed download link) to `frontend/src/components/payment/PaymentReceipt.tsx`, API helpers in `frontend/src/lib/api-client.ts`, printable receipt route `frontend/src/app/receipt/[id]/page.tsx`, and Playwright E2E coverage in `frontend/e2e/mock/checkout.spec.ts`

### Phase 8: Bilingual English / Thai (`EN / ไทย`) UI Switcher (`US8`)

- [X] T059 Create `LanguageProvider`, `useLanguage()`, complete EN/TH dictionary in `frontend/src/lib/i18n.tsx`, reusable `LanguageSwitcher` component in `frontend/src/components/LanguageSwitcher.tsx`, and wrap root layout in `frontend/src/app/layout.tsx`
- [X] T060 Wire EN/TH translations across `page.tsx`, `CatalogSelector.tsx`, `CheckoutForm.tsx`, `PaymentReceipt.tsx`, `StripeElementsProvider.tsx`, `MockCardInputs.tsx`, `receipt/[id]/page.tsx`, and `AdminDashboard.tsx`, plus Playwright E2E test verifying EN ↔ ไทย toggle and persistence across reload in `frontend/e2e/mock/checkout.spec.ts`

**Phase 6 Exit Gate**:
- Clean `git status` with zero tracked secrets and scoped conventional commits ready for GitHub.
- Vercel `backend/vercel.json` and `README.md` complete; Post-Deploy Smoke Test Matrix passes (or paused awaiting user credentials/authorization before live deploy).

---

## Dependencies & Execution Order

### Phase Dependencies
- **Phase 1 (Setup)** → no prerequisites; blocks Phase 2.
- **Phase 2 (Database & Backend)** → depends on Phase 1; blocks Phase 3 API integration and E2E tests.
- **Phase 3 (Frontend & `checkout-mock`)** → depends on Phase 2 Exit Gate.
- **Phase 4 (Security Audit)** → depends on Phase 2 and Phase 3 completion.
- **Phase 5 (`stripe-test` Live Gate)** → depends on Phase 3 & Phase 4 (can report `BLOCKED` if keys absent without blocking Phase 6 config/docs).
- **Phase 6 (Git Commits & Vercel Setup)** → config/docs/commits depend on Phase 4; live Vercel deploy (`T050`) depends on Phase 5 PASS + user credential confirmation.

### User Story Traceability & Independent Test Criteria
- **US1 (P1 — MVP: Core Guest Checkout, 100+ Catalog SKUs & Verified Receipt)**: `T016`, `T017`, `T018`, `T020`, `T023`, `T033`, `T034`, `T036`, `T037`, `T038`, `T040`, `T041` — Independently testable via catalog search/filter + approved payment + signed webhook → verified receipt + `"Start New Order"`.
- **US2 (P2: In-Page 3DS & Decline/Cancel Retry)**: `T022`, `T026`, `T045` — Independently testable via declined card → retry on same order and 3DS challenge/cancel flows.
- **US3 (P2: Duplicate Charge Prevention & Refresh Recovery)**: `T021`, `T028` — Independently testable via concurrent `POST /intents` integration test and double-submit/refresh E2E.
- **US4 (P3: Guest Session Privacy Isolation)**: `T014`, `T027` — Independently testable via cross-session `403`/`404` contract & E2E tests.
- **US5 (P3: Accessible, Validated, Mobile & Light/Dark UI)**: `T019`, `T025`, `T031`, `T032`, `T035` — Independently testable via Unicode/Thai validation fixtures, keyboard `Tab` navigation, `aria-live`, and Light/Dark viewport checks.
- **US6 (P3: Admin Inspection & Safe Test-Data Reset)**: `T051`, `T052`, `T053`, `T054` — Independently testable via `/admin` auth gate, order/payment/webhook inspection (no PAN/CVV/expiry), test-mode `"Clear Test Data"` preserving catalog SKUs, and production/live fail-closed `403` guard.

### Parallel Opportunities
- **Phase 1**: `T003`, `T004`, `T005`, `T006`, `T007` can execute in parallel after `T001`–`T002`.
- **Phase 2**: `T011`, `T012`, `T013`, `T014`, `T015` can execute in parallel; `T016`, `T017`, `T019` can execute in parallel; `T025`, `T026`, `T027` can execute in parallel.
- **Phase 3**: `T030`, `T031`, `T032`, `T033` can execute in parallel; `T034`, `T035`, `T036` can execute in parallel.
- **Phase 6**: `T047` and `T048` can execute in parallel.

### Suggested MVP Scope
- **MVP Increment**: Phase 1 + Phase 2 + Phase 3 (`US1` core checkout + `checkout-mock` gate) delivers a complete, locally verified, PCI-DSS scope-minimized THB guest checkout with ≥ 100 catalog SKUs, verified webhook receipt, and automated Go + Playwright coverage.
