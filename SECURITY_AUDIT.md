# Security & PCI-DSS Scope-Minimization Audit Report

**Project**: Flow Payment App (`001-guest-card-checkout`)  
**Audit Date**: 2026-12-15  
**Scope**: `backend/` (Go + Fiber v2 + `stripe-go/v81` + `pgx/v5`), `frontend/` (Next.js App Router + Tailwind + Stripe Split Elements + `/admin`), PostgreSQL 16 schema, and Vercel Test Mode configuration.  
**Result**: **PASS (0 Critical / 0 High / 0 Medium unmitigated findings)**

---

## 1. PCI-DSS Scope-Minimization Data-Flow Matrix

| Data Element | Stripe Split Elements (`iframe`) | Browser JS Memory | `localStorage` / `sessionStorage` / URL | Go Fiber Backend | PostgreSQL | Application Logs |
|---|---|---|---|---|---|---|
| Raw Card Number (PAN) | Collected directly by Stripe | **Never** | **Never** | **Never** | **Never** | **Never** |
| CVV / CVC | Collected directly by Stripe | **Never** | **Never** | **Never** | **Never** | **Never** |
| Card Expiration (`MM/YY`) | Collected directly by Stripe | **Never** | **Never** | Webhook/reconcile metadata only (`exp_month`, `exp_year`) | Optional metadata (omitted from receipt & admin DTOs) | **Never** |
| Stripe `clientSecret` | Passed to `confirmCardPayment` | In-memory only during submit | **Never** | Live-fetched from Stripe while payable | **Never** | **Never** |
| Masked Card (`brand`, `last4`) | N/A | Receipt / Admin view only | **Never** | Returned in allowlisted DTOs | Stored (`card_brand`, `card_last4`) | **Never** |
| Cardholder Name & Email (PII) | Passed to `billing_details` | Form / Receipt / Admin view | **Never** | Validated & persisted | Stored (`payments`) | **Redacted** (only method/path/status/latency logged) |

---

## 2. Verification of Core Security Controls

| Control Area | Implementation Evidence | Verification Result |
|---|---|---|
| **Zero Hardcoded Secrets** | `.gitignore` blocks `.env` and `.env.*` while tracking `!.env.example`; secret scan across `backend/` and `frontend/src/` returned zero `sk_test_`/`sk_live_`/`whsec_`/`pk_live_` literals (only `sk_live_` prefix check in `CanClearTestData()`). | **PASS** |
| **Fail-Closed Mock Isolation (Backend)** | `backend/internal/config/config.go` rejects `PAYMENT_GATEWAY_MODE=mock` whenever `VERCEL=1` or `APP_ENV=production`. | **PASS** (`TestLoad_FailClosedGuards`) |
| **Fail-Closed Mock Isolation (Frontend)** | `frontend/next.config.ts` throws `FATAL SECURITY GUARD` at build time if `NEXT_PUBLIC_E2E_MOCK_STRIPE=true` when `VERCEL=1` or `APP_ENV=production`; `PaymentProvider.tsx` uses a literal env branch so `MockCardInputs` is tree-shaken from production builds and `@stripe/stripe-js/pure` prevents side-effect loading. | **PASS** (`pnpm build` guard verified) |
| **Server-Owned Pricing & Financial Integrity** | `catalog_skus` and `orders` store `BIGINT amount_minor` (`CHECK` `1000..19900` / `1000..99999900`, `currency = 'thb'`). `POST /api/v1/payments/intents` uses `DisallowUnknownFields` and ignores/rejects client-supplied amounts. | **PASS** (`TestVercelAdapterContract`) |
| **Duplicate Charge Prevention (DB-First)** | `SELECT ... FOR UPDATE` on `orders` + partial unique index `idx_payments_one_active_or_paid_per_order` (`WHERE status NOT IN ('canceled', 'failed')`) + `UNIQUE(stripe_payment_intent_id)` + `(owner_session_hash, idempotency_key)` binding. No DB transaction is held open during external Stripe HTTP calls. | **PASS** (`TestPostgres_ConcurrentReserveAndWebhookAtomicity`) |
| **Webhook Cryptographic & Atomic Integrity** | `POST /api/v1/webhooks/stripe` reads exact raw bytes via `c.BodyRaw()`, verifies `Stripe-Signature` via `webhook.ConstructEvent` pinned to `stripe.APIVersion` (`2025-02-24.acacia`), enforces `livemode=false` and `metadata.app_env` isolation, checks `amount_received == amount_minor` on `succeeded`, fetches unexpanded `latest_charge` outside DB tx, and commits `stripe_webhook_events` + `payments` + `orders.status='paid'` atomically. | **PASS** (`TestWebhookService_MonotonicAndInvariants`) |
| **Guest & Admin Session Isolation (CSRF / XSS / Cookie)** | Same-Origin Next.js rewrite proxy (`/api/v1/:path*`) eliminates `*.vercel.app` PSL cross-site cookie issues. Guest (`flow_checkout_session`, 24h) and Admin (`flow_admin_session`, 8h) cookies use domain-separated HMAC-SHA256 keys (`HttpOnly; SameSite=Lax; Secure` on HTTPS), verified via `hmac.Equal`. Admin password uses SHA-256 + `subtle.ConstantTimeCompare`. Browser `POST`s verify `Origin`/`Referer`. | **PASS** (`TestVercelAdapterContract`, Playwright `admin.spec.ts` & `checkout.spec.ts`) |
| **Production Clear-Test-Data Guard** | `POST /api/v1/admin/clear-test-data` requires authenticated admin session + `"CLEAR_TEST_DATA"` token AND fails closed (`403 Forbidden`) whenever `APP_ENV=production` or `STRIPE_SECRET_KEY` starts with `sk_live_`. | **PASS** (`TestAdminService_FailClosedClearTestData`, `TestHandlers_ErrorAndSecurityPaths`) |
| **CSP, Headers, Body Limits & Rate Limiting** | `frontend/src/middleware.ts` emits per-request nonce CSP (`frame-ancestors 'none'`, `object-src 'none'`, Stripe Elements/3DS/Radar allowlist, **no SRI on `js.stripe.com/v3/`**). Backend enforces 256KB global body limit, 16KB JSON endpoint limit, `Cache-Control: no-store`, trusted-proxy-verified `c.IP()` + `c.Route().Path` bounded rate limiting with periodic pruning (excluding `/api/v1/webhooks/stripe`), trusted-proxy-gated `X-Forwarded-Host` in `OriginCheck`, atomic stale `creating` lease claiming, and parameterized `pgx/v5` SQL. | **PASS** (`TestHandlers_ErrorAndSecurityPaths`, Playwright `checkout.spec.ts`) |

---

## 3. OWASP Top 10 Summary
- **A01 Broken Access Control**: Enforced via `owner_session_hash` ownership checks (`403` cross-session) and isolated `flow_admin_session` cookie (`401` unauthenticated).
- **A02 Cryptographic Failures**: Mandatory TLS (`sslmode=require` or stricter) on Vercel/production DB URLs; `Secure` cookies on HTTPS; HMAC-SHA256 with `hmac.Equal`; constant-time password comparison.
- **A03 Injection**: 100% parameterized `pgx/v5` SQL queries; strict JSON decoding (`DisallowUnknownFields`); shared Unicode/email validation across Zod and Go.
- **A05 Security Misconfiguration**: Fail-closed startup/build guards for mock mode and production `clear-test-data`; `poweredByHeader: false`; strict security headers & nonce CSP.
- **A07 Identification & Authentication Failures**: Strict per-IP rate limiting on `/api/v1/admin/login` (15 req/min); fails closed (`503`) if `ADMIN_PASSWORD` is unset.

---

## 4. Pre-Live Production Checklist (Required Before Switching Off Stripe Test Mode)
1. **PCI-DSS v4.0.1 SAQ-A Eligibility**: Complete SAQ-A attestation and document payment-page script inventory (maintaining Stripe's requirement of **no SRI hash** on `https://js.stripe.com/v3/`).
2. **Stripe Radar & Velocity Rules**: Enable Stripe Radar fraud scoring, velocity limits, and 3DS2 dynamic rules in Stripe Live Dashboard.
3. **Database & Key Rotation**: Provision dedicated production PostgreSQL with `sslmode=verify-full`, rotate `CHECKOUT_SESSION_SECRET` and `ADMIN_PASSWORD`, and verify `APP_ENV=production` disables `Clear Test Data`.
4. **Distributed Rate Limiting**: Replace in-memory rate limiter with Redis/Upstash or Vercel WAF rules for multi-instance production scale.
5. **PII Retention Policy**: Define automated retention/anonymization schedule for `payments.cardholder_name` and `payments.email` per PDPA/GDPR requirements.
