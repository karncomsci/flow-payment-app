# Quickstart & Validation Guide: Guest Card Checkout (THB)

**Feature**: `001-guest-card-checkout` | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

## 1. Prerequisites
- **Go**: `1.23+` (verified locally on `go1.27.4`; note that `go test -race` on Windows requires `CGO_ENABLED=1` and `gcc` in `PATH`, or running inside a Linux `golang` Docker container).
- **Node.js & pnpm**: `Node 20+` (`v24.22.1` verified) and `pnpm`.
- **Docker**: Docker Desktop / Engine for local PostgreSQL 16 (`docker-compose.yml`).
- **Stripe CLI** *(optional — required only for Profile B `stripe-test` live sandbox tests)*.

## 2. Local Environment Setup
1. Copy `backend/.env.example` → `backend/.env.local` and `frontend/.env.example` → `frontend/.env.local`.
2. Ensure `.gitignore` ignores `.env.local` while tracking `.env.example` (`git check-ignore -v backend/.env.local frontend/.env.local`).
3. Start PostgreSQL 16 and apply schema + 100+ catalog SKUs:
   - `docker compose up -d postgres`
   - Run `backend/cmd/migrate` with `DIRECT_DATABASE_URL` pointing to local PostgreSQL (`sslmode=disable` locally only).

## 3. Verification Gates (Local First)

### Gate A — Backend Tests (Go)
Runs offline unit tests, `handler.Handler(w, r)` Vercel adapter contract tests (`RequestURI=""` & `"/api/index.go"`), and real PostgreSQL integration tests (when `TEST_DATABASE_URL` is set):
- `cd backend`
- `go test -v -race -coverpkg=./internal/service,./internal/handler,./internal/app -cover ./...`
  - Expect `>= 80%` statement coverage on `internal/service` and `internal/handler`, zero race conditions.

### Gate B — Frontend Production Build & Fail-Closed Mock Guard
- Verify `NEXT_PUBLIC_E2E_MOCK_STRIPE=false` succeeds with `pnpm build` in `frontend/`.
- Verify setting `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` with `VERCEL=1` fails `pnpm build` immediately.

### Gate C — Playwright E2E Profile 1: `checkout-mock` (Default Offline/CI Gate)
- Command (from `frontend/`): `npx playwright test` (defaults to `--project=checkout-mock`).
- Validates:
  - Searching/filtering 100+ catalog items (`฿10.00`–`฿199.00`).
  - Inline validation + Thai/Unicode cardholder names + keyboard `Tab` order + `aria-live` alerts.
  - Light & Dark color-scheme legibility (`prefers-color-scheme: light` and `dark`).
  - Polling `"Verifying payment..."` until signed webhook fixture commits `succeeded`, rendering receipt (without card expiry) + `"Start New Order"` button.
  - Timeout UX (`"Payment is still being verified"` + `"Check Status Again"`), decline retry on same order, double-submit + refresh recovery, cross-session `403`/`404` isolation, and zero PAN/CVV/`clientSecret` leaks in storage, URL, console, or network payloads.
  - Admin Dashboard (`/admin`): unauthenticated denial, login with `ADMIN_PASSWORD`, inspection of orders/payments/webhooks (no PAN/CVV/expiry), `"Clear Test Data"` clearing transactions while preserving the 100+ catalog SKUs, and sign-out.

### Gate D — Playwright E2E Profile 2: `stripe-test` (Live Stripe Test Mode Sandbox)
- Requires real Stripe Test keys (`pk_test_...`, `sk_test_...`) in `.env.local` and:
  `stripe listen --api-version <pinned_v81_version> --forward-to http://localhost:8080/api/v1/webhooks/stripe`
- Command (from `frontend/`): `npx playwright test --project=stripe-test`
- Tests real Stripe Split Elements (`frameLocator`):
  - Approved card (`4242 4242 4242 4242`), Declined card (`4000 0000 0000 0002`), and 3DS2 challenge (`4000 0027 6000 3184`) + canceled 3DS retry + mid-poll refresh.

## 4. Vercel Deployment (Stripe Test Mode) & Post-Deploy Smoke Matrix
Only after local gates pass and user confirms credentials:
1. Run `backend/cmd/migrate` against Neon `DIRECT_DATABASE_URL` before deploying traffic.
2. Deploy two Vercel Projects (`backend` Root Directory = `backend`; `frontend` Root Directory = `frontend` with `BACKEND_API_ORIGIN` pointing to `backend` and `NEXT_PUBLIC_*` set before build).
3. Register `https://<backend>/api/v1/webhooks/stripe` in Stripe Dashboard (Test Mode) pinned to `stripe.APIVersion`, configure Vercel Deployment Protection so Stripe webhooks are not blocked (`401`), and set the hosted `STRIPE_WEBHOOK_SECRET` in Vercel `backend` Secret env vars.
4. Execute the 6-step Post-Deploy Smoke Test Matrix documented in [contracts/api-contract.md](./contracts/api-contract.md) and `payment-system-prompt.md` Section 9 Phase 6.
