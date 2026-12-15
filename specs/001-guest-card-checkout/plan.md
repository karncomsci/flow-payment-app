# Implementation Plan: Guest Card Checkout (THB)

**Branch**: `001-guest-card-checkout` | **Date**: 2026-12-15 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-guest-card-checkout/spec.md`

## Summary

Build a PCI-DSS scope-minimized, server-priced THB (`฿10.00–฿199.00`) Guest Card Checkout application in a two-project monorepo (`frontend/` and `backend/`). Guests browse/search/filter ≥ 100 server-owned catalog items, pay via Stripe Split Elements (`CardNumberElement`, `CardExpiryElement`, `CardCvcElement`) with in-page 3DS2 and automatic Light/Dark mode theme tokens, and receive a server-confirmed receipt (omitting card expiration dates) only after Stripe webhook settlement is atomically committed to PostgreSQL. All browser API calls route through a Next.js Same-Origin Rewrite Proxy with HMAC-SHA256 `HttpOnly; SameSite=Lax` guest session cookies to avoid `*.vercel.app` PSL cross-site cookie blocking, while Go Fiber v2 handles local execution (`cmd/localserver`) and Vercel Go Serverless (`api/index.go`) backed by Neon pooled PostgreSQL (`pgx/v5`).

## Technical Context

**Language/Version**: Backend Go `1.24` (`go1.27.4` verified locally) + Frontend TypeScript `5.x` / Next.js `15+` App Router (React `19`, Node `24.22.1`, `pnpm 10.33.2`)

**Primary Dependencies**:
- **Backend**: `github.com/gofiber/fiber/v2`, `github.com/gofiber/fiber/v2/middleware/adaptor`, pinned `github.com/stripe/stripe-go/v81` (aligned with `stripe.APIVersion`), `github.com/jackc/pgx/v5` (`pgxpool`, `QueryExecModeExec`), `golang.org/x/text/unicode/norm`
- **Frontend**: `next`, `react`, `tailwindcss` (CSS variable theme tokens for Light/Dark mode), `@stripe/stripe-js`, `@stripe/react-stripe-js`, `zod` (versions pinned in `pnpm-lock.yaml`)

**Storage**: PostgreSQL 16 (`docker-compose.yml` locally; Neon/managed pooled PostgreSQL for Vercel Test Mode via split `DATABASE_URL` pooled runtime + `DIRECT_DATABASE_URL` unpooled migrations)

**Testing**:
- **Backend**: Go `testing` unit tests (mocked Repository & Gateway), Vercel `handler.Handler(w, r)` `net/http/httptest` contract tests, real PostgreSQL integration tests (`TEST_DATABASE_URL`, `-race -coverpkg=./internal/service,./internal/handler,./internal/app` targeting `>= 80%` statement coverage on `service` and `handler`; Windows `-race` requires MinGW `gcc` or Linux Docker `golang` runner)
- **Frontend**: Playwright E2E with two profiles (`checkout-mock` default offline/CI gate + `stripe-test` opt-in live Stripe sandbox gate)

**Target Platform**: Local Docker + localhost dev stack, deploying to two Vercel Projects (`frontend` Next.js + `backend` Go Serverless Function in `sin1` co-located with Neon PostgreSQL) under Stripe Test Mode

**Project Type**: Monorepo web application (`frontend/` + `backend/`)

**Performance Goals**: End-to-end checkout confirmation under normal Test Mode conditions `< 15s` (`SC-001`); `/health` DB ping budget `3–5s` (accommodating Neon scale-to-zero cold wake); bounded frontend polling with exponential backoff

**Constraints**:
- Strict PCI-DSS scope minimization: zero raw PAN/CVV in app JS state, Go Fiber memory, logs, or PostgreSQL; zero third-party analytics/session-replay on checkout; fail-closed mock isolation guards on both frontend and backend
- Fiber global `BodyLimit = 256KB` with route-level `<= 16KB` limit on JSON client endpoints; `DisallowUnknownFields`; `Cache-Control: no-store` on all checkout/payment responses; per-request nonce CSP in `frontend/src/middleware.ts`
- No open DB transactions during external Stripe HTTP calls; strict `1 active or succeeded payment per order` via PostgreSQL partial unique index

**Scale/Scope**: ≥ 100 seeded THB catalog SKUs (`1000..19900` satang), single-item guest checkout orders, password-protected Admin Dashboard (`/admin`) with test-mode-only data reset, 10 REST/webhook endpoints, automatic Light/Dark mode UI, and `SECURITY_AUDIT.md`

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Pre-Design Status | Post-Design Verification |
|---|---|---|
| **I. PCI-DSS Scope Minimization (NON-NEGOTIABLE)** | PASS | Verified in `data-model.md` & `contracts/api-contract.md`: PAN/CVV stay strictly inside Stripe Split Elements iframes; PostgreSQL & logs store zero PAN/CVV; receipt DTO omits expiry (`FR-014`); third-party analytics/session-replay prohibited; CSP excludes SRI on `js.stripe.com/v3/`. |
| **II. Server-Owned Pricing & Financial Integrity (NON-NEGOTIABLE)** | PASS | Verified: `POST /api/v1/payments/intents` accepts only `{ orderId, cardholderName, email }` (`DisallowUnknownFields`); `catalog_skus` & `orders` store `BIGINT amount_minor` (`1000..19900` satang, `currency = 'thb'`) enforced by PostgreSQL `CHECK` constraints. |
| **III. Database-First Duplicate Charge Prevention (NON-NEGOTIABLE)** | PASS | Verified: `SELECT ... FOR UPDATE` on `orders` reserves `creating` payment row before calling Stripe outside any DB transaction; partial unique index `WHERE status NOT IN ('canceled', 'failed')` enforces 1 active/paid payment per order; `Idempotency-Key` bound to `(owner_session_hash, idempotency_key)` + normalized request hash without storing `clientSecret`. |
| **IV. Server-Confirmed Receipt Only (NON-NEGOTIABLE)** | PASS | Verified: UI polls `"Verifying payment..."` across all non-terminal states and renders `PaymentReceipt` only when `GET /api/v1/payments/:id` returns `succeeded` committed by verified webhook (`c.BodyRaw()` + `webhook.ConstructEvent`) or bounded server reconciliation. |
| **V. Zero Hardcoded Secrets & Fail-Closed Mock Isolation (NON-NEGOTIABLE)** | PASS | Verified: `.env.local` ignored by `.gitignore` (`!.env.example` tracked); backend startup guard allows `mock` only when `(development\|test) && VERCEL != 1`; frontend `next.config.ts` fails build if `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` on `VERCEL=1` or `production`, and `PaymentProvider` tree-shakes `MockCardInputs`. |
| **VI. Shared Validation & Security-by-Default** | PASS | Verified: Aligned NFC/Unicode (`2–100` code points, `>= 1 \p{L}`) & email validation in Zod + Go; Same-Origin Next.js proxy + `HttpOnly; SameSite=Lax` cookie + `Origin` check; `pgx` parameterized SQL; nonce CSP; trusted-proxy `X-Vercel-Forwarded-For` rate limiting (excluding webhook); `SECURITY_AUDIT.md` required in Phase 4. |
| **VII. Local Verification Gate & Clean Repository Hygiene** | PASS | Verified: All 4 local gates (Go unit + adapter contract + real Postgres integration + Playwright `checkout-mock` / `stripe-test`) precede Vercel deployment; `.gitignore` and scoped commits enforced. |

## Project Structure

### Documentation (this feature)

```text
specs/001-guest-card-checkout/
├── plan.md              # This file (/speckit-plan command output)
├── research.md          # Phase 0 architectural & integration decisions
├── data-model.md        # Phase 1 PostgreSQL schema, state machine & shared validation rules
├── quickstart.md        # Phase 1 runnable local & Vercel validation guide
├── contracts/
│   ├── api-contract.md  # Canonical REST & Stripe webhook contract
│   └── openapi.yaml     # OpenAPI 3.1 endpoint specification
└── tasks.md             # Phase 2 output (/speckit-tasks command - NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
.
├── backend/                          # Vercel Project #2 (Root Directory: backend) — Go + Fiber v2
│   ├── api/
│   │   └── index.go                  # Sole .go file in api/: package handler, Handler(w, r) via adaptor.FiberApp
│   ├── cmd/
│   │   ├── localserver/main.go       # Local HTTP server + graceful shutdown (avoids Vercel Go auto-detect)
│   │   └── migrate/main.go           # Explicit CLI migration + 100+ SKU seeder over DIRECT_DATABASE_URL
│   ├── internal/
│   │   ├── app/                      # Shared Fiber app factory + adapter contract tests
│   │   ├── auth/                     # HMAC-SHA256 guest & admin session cookie signers + constant-time ADMIN_PASSWORD check
│   │   ├── config/                   # .env.local / OS env loader + fail-closed mock, admin clear & TLS guards
│   │   ├── db/                       # Process-scoped pgxpool singleton (retryable mutex lazy-init)
│   │   ├── domain/                   # CatalogSKU, Order, Payment, WebhookEvent, IdempotencyRecord, state machine
│   │   ├── gateway/                  # PaymentGateway interface + StripeGateway (v81) + MockGateway (dev/test only)
│   │   ├── handler/                  # Fiber handlers (health, catalog, checkout, payments, webhooks, admin) & strict DTOs
│   │   ├── middleware/               # Trusted-proxy rate limiter, security headers, Origin check, redacting logger
│   │   ├── repository/               # PostgreSQL pgx/v5 queries, atomic reservation, webhook tx, admin queries/reset & integration tests
│   │   └── service/                  # Catalog, checkout, payment reservation, idempotency, webhook, reconciliation & admin logic
│   ├── migrations/                   # SQL up/down migrations + >= 100 THB catalog SKUs seed
│   ├── vercel.json                   # "$schema", "framework": null, regions: ["sin1"], maxDuration: 30, rewrites -> /api/index
│   ├── .env.example
│   ├── go.mod
│   └── go.sum
├── frontend/                         # Vercel Project #1 (Root Directory: frontend) — Next.js App Router + Tailwind
│   ├── src/
│   │   ├── middleware.ts             # Per-request CSP nonce generation & security headers
│   │   ├── app/
│   │   │   ├── layout.tsx            # <html lang="en">, metadata
│   │   │   ├── globals.css           # Light/Dark CSS variable theme tokens (@theme mapping)
│   │   │   ├── page.tsx              # Guest Checkout page
│   │   │   └── admin/
│   │   │       └── page.tsx          # Password-protected Admin Dashboard (/admin)
│   │   ├── components/
│   │   │   ├── admin/
│   │   │   │   └── AdminDashboard.tsx # Admin login, overview tables (orders/payments/webhooks) & test-only Clear Test Data
│   │   │   └── payment/
│   │   │   ├── CatalogSelector.tsx   # Search/filter >= 100 THB SKUs (฿10.00–฿199.00)
│   │   │   ├── PaymentProvider.tsx   # Literal NEXT_PUBLIC_E2E_MOCK_STRIPE branch (tree-shaken)
│   │   │   ├── StripeElementsProvider.tsx # Split Elements theme-synced options.style
│   │   │   ├── MockCardInputs.tsx    # Test-only mock card inputs (excluded from prod builds)
│   │   │   ├── CheckoutForm.tsx      # 5-input form, inline validation, 3DS modal, polling & "Check Status Again"
│   │   │   ├── PaymentReceipt.tsx    # Server-confirmed receipt (no expiry, null fallback, "Start New Order")
│   │   │   └── ErrorAlert.tsx        # Accessible aria-live / role="alert" banner
│   │   ├── lib/
│   │   │   ├── validation.ts         # Shared Zod rules (Unicode/Thai name, email)
│   │   │   ├── api-client.ts         # Same-origin /api/v1/* client + Idempotency-Key helper
│   │   │   └── polling.ts            # Bounded exponential backoff status poller
│   │   └── types/
│   │       └── payment.ts            # Canonical API DTO TypeScript interfaces
│   ├── e2e/
│   │   ├── mock/                     # Profile A: checkout-mock specs & signed webhook fixture helper
│   │   └── stripe/                   # Profile B: stripe-test real Stripe Elements & 3DS specs
│   ├── next.config.ts                # Same-origin /api/v1/* rewrite proxy + NEXT_PUBLIC_E2E_MOCK_STRIPE build guard
│   ├── .env.example
│   └── playwright.config.ts          # Default runs checkout-mock only; stripe-test is explicit opt-in
├── docker-compose.yml                # Local PostgreSQL 16 with healthcheck
├── SECURITY_AUDIT.md                 # Data-flow table, PCI scope evidence, OWASP review & pre-live checklist
├── .gitignore                        # Ignores .env, .env.* with !.env.example exceptions
└── README.md                         # Local setup, migrations, both E2E profiles, Stripe CLI, GitHub & Vercel guide
```

**Structure Decision**: Adopted a monorepo layout separating `backend/` (Go Fiber v2 + Vercel Go Serverless Function) and `frontend/` (Next.js App Router + Tailwind CSS) as independent Vercel Root Directory projects, linked in browser traffic through `frontend/next.config.ts` Same-Origin `rewrites()` so guest session cookies remain first-party (`SameSite=Lax`) without hitting `*.vercel.app` PSL restrictions.

## Complexity Tracking

> **No Constitution violations.** All architectural choices directly satisfy Principles I–VII.

| Design Choice | Why Needed | Simpler Alternative Rejected Because |
|---|---|---|
| Two-project monorepo + Next.js Same-Origin Rewrite Proxy (`next.config.ts`) | Keeps Go Fiber API cleanly separated while making browser requests first-party so `HttpOnly; SameSite=Lax` cookies work on `*.vercel.app` (Safari ITP/PSL) without exposing Bearer tokens in JS storage. | Direct cross-origin `fetch` between `frontend.vercel.app` and `backend.vercel.app` drops `SameSite=Lax` cookies and causes Safari ITP to block `SameSite=None` cookies. |
| Separate `DATABASE_URL` (pooled) and `DIRECT_DATABASE_URL` (unpooled) | Serverless runtime needs `pgx.QueryExecModeExec` + `MinConns: 0` over Neon `-pooler`, whereas DDL migrations require unpooled direct connections. | Single pooled URL fails or hangs DDL advisory locks during `cmd/migrate`; running migrations on cold start introduces serverless DDL races. |
