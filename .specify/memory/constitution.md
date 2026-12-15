<!--
Sync Impact Report:
- Version change: template -> 1.0.0 (initial ratification)
- Modified principles: None (initial adoption from project principles)
- Added sections:
  - Core Principles (I. PCI-DSS Scope Minimization, II. Server-Owned Pricing & Financial Integrity, III. Database-First Duplicate Charge Prevention, IV. Server-Confirmed Receipt Only, V. Zero Hardcoded Secrets & Fail-Closed Mock Isolation, VI. Shared Validation & Security-by-Default, VII. Local Verification Gate & Clean Repository Hygiene)
  - Security & Compliance Constraints
  - Development Workflow & Quality Gates
  - Governance
- Removed sections: None
- Follow-up TODOs: None
-->
# Flow Payment App Constitution

## Core Principles

### I. PCI-DSS Scope Minimization (NON-NEGOTIABLE)
The application MUST NOT store, process in client-side JavaScript state, transmit through application servers, or log raw Primary Account Numbers (PAN) or Card Verification Values (CVV/CVC). All sensitive cardholder fields MUST be collected exclusively through isolated, provider-hosted card elements. PostgreSQL and application logs MUST persist only non-sensitive masked card metadata (`card_brand`, `card_last4`, `exp_month`, `exp_year`) and gateway references. Third-party analytics, session-replay, and DOM-capturing scripts MUST NOT be loaded on checkout routes. Rationale: Minimizing cardholder data exposure reduces PCI-DSS compliance scope and prevents catastrophic credential leakage.

### II. Server-Owned Pricing & Financial Integrity (NON-NEGOTIABLE)
Payment amounts and currency (`THB`) MUST be determined exclusively on the server from authoritative order/catalog records; browser-supplied amounts or currencies MUST be rejected or ignored. All monetary values MUST be represented, persisted, and transmitted as integer minor units (`amount_minor` in satang) across backend services and PostgreSQL, guarded by server and database `CHECK` constraints. Rationale: Client-controlled pricing enables tampering, while integer minor units eliminate floating-point rounding defects.

### III. Database-First Duplicate Charge Prevention (NON-NEGOTIABLE)
Each order MUST permit at most one active or succeeded payment, enforced at the PostgreSQL layer via a partial unique index alongside `Idempotency-Key` binding. The backend MUST reserve the payment record in PostgreSQL before calling any external payment gateway, and MUST NOT hold open database transactions during external HTTP calls. Rationale: Code-only checks suffer from race conditions and crash windows; database constraints guarantee financial integrity under concurrency.

### IV. Server-Confirmed Receipt Only (NON-NEGOTIABLE)
The frontend MUST NOT display a confirmed payment receipt solely from a browser-side gateway callback. A successful payment receipt MUST be rendered only after the backend persists `succeeded` (and marks the parent order paid) from a cryptographically verified webhook or bounded server-side gateway verification. Rationale: Client callbacks can be spoofed, interrupted, or outrun backend settlement.

### V. Zero Hardcoded Secrets & Fail-Closed Mock Isolation (NON-NEGOTIABLE)
All secrets—including API keys, webhook signing secrets, database connection strings, and session secrets—MUST live exclusively in `.env.local` for local development and Vercel Secrets in deployment; secrets MUST NEVER be hardcoded or committed to version control (only `.env.example` placeholder files may be committed). Both the frontend (at build time) and the backend (at startup) MUST enforce fail-closed guards that block mock card/gateway modes from executing in Production or Vercel environments. Rationale: Accidental secret commits or active mock modes in production create immediate financial and security breaches.

### VI. Shared Validation & Security-by-Default
Every user input MUST be validated with aligned rules across both frontend and backend (explicitly supporting Thai and Unicode cardholder names). The architecture MUST enforce defenses against SQL injection, XSS, CSRF, and cross-site cookie blocking (via same-origin proxy topology where applicable), redact sensitive tokens, payloads, headers, and PII from logs, and maintain a verified `SECURITY_AUDIT.md` document. Rationale: Consistent input validation and defense-in-depth prevent injection, bypass, and data-leak vulnerabilities.

### VII. Local Verification Gate & Clean Repository Hygiene
All local verification suites—Go unit tests, Vercel adapter contract tests, real PostgreSQL integration tests, and Playwright E2E tests—MUST pass locally before preparing or executing any Vercel deployment (Stripe Test Mode). Git history and `.gitignore` rules MUST exclude `.env` and `.env.*` (with explicit `!.env.example` exceptions) and keep commits strictly scoped to task changes. Rationale: Local verification prevents broken deployments and enforces repeatable, auditable delivery.

## Security & Compliance Constraints
- All browser-to-gateway, browser-to-app, and backend-to-database communications in deployed environments MUST enforce TLS/HTTPS (`sslmode=require` or stricter for cloud PostgreSQL) alongside strict Content Security Policy (CSP) and security headers.
- All webhook handlers MUST verify cryptographic signatures over exact raw request bytes prior to parsing or applying state transitions, enforce monotonic state updates, and deduplicate processed events atomically within a single database transaction.
- Before advancing beyond Stripe Test Mode to live production processing, a formal `SECURITY_AUDIT.md` pre-live review MUST verify SAQ-A eligibility, script integrity controls, and gateway fraud/velocity protections.

## Development Workflow & Quality Gates
- All new features MUST progress through the structured specification workflow (`/speckit-constitution` -> `/speckit-specify` -> `/speckit-clarify` -> `/speckit-plan` -> `/speckit-tasks` -> `/speckit-analyze` -> `/speckit-implement`) so architectural invariants and security controls are verified before implementation.
- No implementation phase may advance past its verification checkpoint until required automated tests pass without race conditions (`-race`), fail-closed guards are confirmed, and no untracked secrets exist in the repository.
- Code reviews and `SECURITY_AUDIT.md` updates MUST confirm strict compliance with Core Principles I–VII prior to release or deployment.

## Governance
- This Constitution supersedes conflicting practices, implementation shortcuts, or ad-hoc plans across the repository.
- Amendments require an explicit pull request or documented governance review, an updated Sync Impact Report, and a semantic version bump: **MAJOR** for backward-incompatible principle removals or redefinitions, **MINOR** for new principles or materially expanded governance, and **PATCH** for clarifications or non-semantic edits.
- All specifications, implementation plans, task lists, and code reviews MUST verify alignment with this Constitution; any temporary exception MUST be explicitly documented, justified, and time-bounded.

**Version**: 1.0.0 | **Ratified**: 2026-12-15 | **Last Amended**: 2026-12-15
