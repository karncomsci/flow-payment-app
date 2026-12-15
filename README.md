# Flow Payment App — Guest Card Checkout (THB) & Admin Console

PCI-DSS scope-minimized **Guest Card Checkout (THB)** built with **Go + Fiber v2 + `stripe-go/v81` + `pgx/v5`**, **Next.js App Router + Tailwind CSS + Stripe Split Elements**, **PostgreSQL 16**, and a password-protected **Admin Console (`/admin`)**.

## Architecture Highlights
- **Monorepo (2 Vercel Projects)**: `frontend/` (Next.js App Router) + `backend/` (Go Fiber v2 local server & Vercel Go Serverless `api/index.go`).
- **PCI-DSS Scope Minimization**: Raw PAN and CVV are collected strictly inside Stripe Split Elements iframes and never touch JS state, Go Fiber, logs, or PostgreSQL.
- **Server-Owned THB Pricing**: 120 seeded sample SKUs (`฿10.00–฿199.00`, stored as `BIGINT amount_minor` in satang).
- **DB-First Duplicate Prevention**: `SELECT ... FOR UPDATE` on `orders` + PostgreSQL partial unique index (`WHERE status NOT IN ('canceled', 'failed')`) + `Idempotency-Key` binding; no open DB transaction during Stripe HTTP calls.
- **Same-Origin Proxy Topology**: `frontend/next.config.ts` proxies `/api/v1/:path*` and `/health` same-origin to `BACKEND_API_ORIGIN`, avoiding `*.vercel.app` PSL / Safari ITP cross-site cookie blocking.
- **Admin Console (`/admin`)**: Password-protected (`ADMIN_PASSWORD` in `.env.local`), isolated `HttpOnly` admin cookie, inspect orders/payments/webhook events (no PAN/CVV/expiry), plus fail-closed `"Clear Test Data"` restricted strictly to non-production test mode.

---

## 1. Local Setup

### Prerequisites
- Go `1.24+` (Windows `go test -race` requires `CGO_ENABLED=1` and MinGW `gcc` in `PATH`)
- Node.js `20+` & `pnpm`
- Docker Desktop (for PostgreSQL 16 on port `5433`)
- Stripe CLI *(optional — required only for live `stripe-test` sandbox mode)*

### Environment Files
Copy templates to `.env.local` (ignored by `.gitignore`):
```powershell
Copy-Item backend\.env.example backend\.env.local
Copy-Item frontend\.env.example frontend\.env.local
```

### Start PostgreSQL 16 & Run Migrations
```powershell
docker compose up -d --wait postgres
$env:DIRECT_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:5433/flow_payment?sslmode=disable"
go -C backend run ./cmd/migrate
$env:DIRECT_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:5433/flow_payment_test?sslmode=disable"
go -C backend run ./cmd/migrate
```

---

## 2. Local Verification Gates

### Backend Tests (Unit, Vercel Adapter Contract & Real PostgreSQL Integration)
```powershell
$env:CGO_ENABLED="1"
$env:TEST_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:5433/flow_payment_test?sslmode=disable"
go -C backend test -v -race "-coverpkg=./internal/service,./internal/handler,./internal/app" -cover ./...
```

### Frontend Build & Fail-Closed Mock Guard
```powershell
# Must SUCCEED:
$env:NEXT_PUBLIC_E2E_MOCK_STRIPE="false"; pnpm --dir frontend run build

# Must FAIL immediately (fail-closed guard):
$env:NEXT_PUBLIC_E2E_MOCK_STRIPE="true"; $env:VERCEL="1"; pnpm --dir frontend run build
```

### Playwright E2E — Profile A: `checkout-mock` (Default Offline/CI Gate)
```powershell
pnpm --dir frontend exec playwright test
```

### Playwright E2E — Profile B: `stripe-test` (Live Stripe Test Mode Sandbox)
1. Configure real Stripe Test keys (`sk_test_...`, `pk_test_...`) in `backend/.env.local` & `frontend/.env.local` (`PAYMENT_GATEWAY_MODE=stripe`, `NEXT_PUBLIC_E2E_MOCK_STRIPE=false`).
2. Start Stripe webhook forwarding pinned to `stripe-go/v81`'s API version (`2025-02-24.acacia`) and copy the printed `whsec_...` into `backend/.env.local`:
   ```powershell
   stripe listen --api-version 2025-02-24.acacia --forward-to http://127.0.0.1:8080/api/v1/webhooks/stripe
   ```
3. Start backend (`go -C backend run ./cmd/localserver`) and frontend (`pnpm --dir frontend dev`), then run:
   ```powershell
   pnpm --dir frontend exec playwright test --project=stripe-test
   ```

---

## 3. GitHub Push Workflow
```powershell
git remote add origin https://github.com/<your-username>/<your-repo>.git
git push -u origin main
```

---

## 4. Vercel Deployment (Two Projects — Stripe Test Mode)

1. **Provision Neon PostgreSQL** (region `ap-southeast-1` / `sin1`), copy pooled `DATABASE_URL` (`sslmode=require`) and unpooled `DIRECT_DATABASE_URL`, and run migrations once from local:
   ```powershell
   $env:DIRECT_DATABASE_URL="<neon-direct-url>"
   go -C backend run ./cmd/migrate
   ```
2. **Vercel Project #1 (`backend`)**:
   - Root Directory: `backend` (uses `backend/vercel.json`, `framework: null`, `sin1`, `maxDuration: 30`).
   - Set Vercel Secret env vars: `APP_ENV=development` (or `staging`/`test` while in Test Mode), `PAYMENT_GATEWAY_MODE=stripe`, `DATABASE_URL` (pooled, `sslmode=require`), `STRIPE_SECRET_KEY` (`sk_test_...`), `STRIPE_WEBHOOK_SECRET` (from Step 4), `CHECKOUT_SESSION_SECRET` (≥ 32 random bytes), `ADMIN_PASSWORD`, `ALLOWED_ORIGINS=https://<frontend-domain>`.
   - Ensure Vercel Deployment Protection does not block `POST /api/v1/webhooks/stripe`.
3. **Vercel Project #2 (`frontend`)**:
   - Root Directory: `frontend`.
   - Set env vars before build: `BACKEND_API_ORIGIN=https://<backend-domain>`, `NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY` (`pk_test_...`), `NEXT_PUBLIC_E2E_MOCK_STRIPE=false`.
4. **Register Stripe Test Mode Webhook**:
   - Endpoint URL: `https://<backend-domain>/api/v1/webhooks/stripe`
   - API Version: `2025-02-24.acacia`
   - Events: `payment_intent.succeeded`, `payment_intent.payment_failed`, `payment_intent.processing`, `payment_intent.canceled`
   - Copy signing secret (`whsec_...`) into Vercel `backend` `STRIPE_WEBHOOK_SECRET` and redeploy `backend`.

### Post-Deploy Smoke Test Matrix (6 Steps)
1. `GET https://<frontend>/health` returns `200 {"status":"ok"}`.
2. Open `https://<frontend>/`, search/select a THB SKU, verify Dark/Light contrast and Stripe Split Elements render cleanly.
3. Complete checkout with Stripe Test card `4242 4242 4242 4242` → verify `"Verifying payment..."` transitions to confirmed receipt (`VISA **** 4242`, no expiry) after Stripe webhook delivery.
4. Test declined card (`4000 0000 0000 0002`) → friendly error → retry with `4242...` on same order.
5. Test 3DS2 card (`4000 0027 6000 3184`) → in-page modal challenge → confirmed receipt.
6. Open `https://<frontend>/admin` → sign in with `ADMIN_PASSWORD` → confirm orders, payments, and webhook events appear without PAN/CVV/expiry.

See [SECURITY_AUDIT.md](./SECURITY_AUDIT.md) for the full PCI-DSS & OWASP security report.
