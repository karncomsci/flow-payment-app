# Feature Specification: Guest Card Checkout (THB)

**Feature Branch**: `001-guest-card-checkout`

**Created**: 2026-12-15

**Status**: Draft

**Input**: User description: "สร้างเว็บเพจระบบรับชำระเงินออนไลน์ด้วยบัตรเครดิต/เดบิต สกุลเงินบาท (THB) สำหรับลูกค้าทั่วไป (Guest Checkout โดยยังไม่ต้องสมัครสมาชิก) พร้อมรายการสินค้าตัวอย่างที่กำหนดราคาฝั่งเซิร์ฟเวอร์, ฟอร์ม 5 ช่อง, ความปลอดภัยข้อมูลบัตร, การรองรับภาษาไทย/Unicode และ Screen Reader, การยืนยันตัวตน 3DS ในหน้าเดิม, ป้องกันการตัดเงินซ้ำ, กู้คืนสถานะเมื่อรีเฟรช, แสดงใบเสร็จเมื่อเซิร์ฟเวอร์ยืนยันผลแล้วเท่านั้น และแยกสิทธิ์การเข้าถึงตามเซสชัน"

## Clarifications

### Session 2026-12-15

- Q: สำหรับรายการสินค้าตัวอย่างขั้นต่ำ 100 รายการ (ราคา ฿10.00–฿199.00) บนหน้า checkout ควรให้ลูกค้าเลือกซื้อแบบใด และหลังจ่ายสำเร็จควรมีปุ่มเริ่มคำสั่งซื้อใหม่หรือไม่? → A: Single selectable item per order from a server-owned catalog of at least 100 sample items priced ฿10.00–฿199.00 (with search/filter), plus a "Start New Order" button after confirmed payment to start a fresh unpaid order in the same session.
- Q: หากหน้าเว็บแสดงสถานะ "Verifying payment..." จนครบเวลาตรวจสอบอัตโนมัติสูงสุดแล้วยังไม่ได้รับผลยืนยันจากเซิร์ฟเวอร์ ควรแสดงข้อความและปุ่มดำเนินการต่อแบบใดให้ลูกค้า? → A: Display "Payment is still being verified" with the transaction reference and a manual "Check Status Again" button to re-check server status without charging again.
- Q: บนหน้าใบเสร็จรับเงิน ควรแสดงวันหมดอายุบัตร (MM/YY) ด้วยหรือไม่ และควรแสดงอีเมลของผู้ชำระแบบเต็มหรือปกปิดบางส่วน? → A: Omit card expiration date from the receipt view (display only card brand and masked last 4 digits **** 4242) and display the full cardholder name and email exclusively to the verified owning guest session.
- Q: หน้าเว็บชำระเงินควรรองรับโหมดสีแบบใด และขั้นสุดท้ายสำหรับการ deploy ขึ้นสภาพแวดล้อมทดสอบควรจัดเตรียมเฉพาะไฟล์ตั้งค่ากับคู่มือ หรือให้ดำเนินการ deploy จริงเมื่อมี credentials พร้อม? → A: Support both light and dark color modes following the user's device preference with legible contrast across all inputs, and prepare full hosted test-mode deployment configuration/instructions with live test-mode deployment executed once local verification gates pass and credentials are explicitly provided and confirmed.
- Q: ระบบควรมีหน้า Admin สำหรับตรวจสอบและเคลียร์ข้อมูลหรือไม่? → A: Yes — include a password-protected Admin Dashboard (`/admin`) where administrators can inspect orders, payment attempts (masked card brand and last 4 digits only; never PAN, CVV, or card expiry), and processed webhook events, plus a fail-closed `"Clear Test Data"` action restricted strictly to non-production test environments (preserving the seeded catalog).
- Q: หลังชำระเงินสำเร็จ ระบบควรรองรับการพิมพ์/ดาวน์โหลดใบเสร็จ PDF และการส่งใบเสร็จพร้อมลิงก์ดาวน์โหลดผ่านอีเมลหรือไม่? → A: Yes — once payment reaches server-confirmed `succeeded`, customers can Print/Save PDF directly from the receipt view, download a server-generated PDF (`receipt.pdf`), and send the receipt to their specified email address with a time-limited HMAC-signed download link (omitting PAN, CVV, and card expiration date).
- Q: หน้าเว็บควรรองรับการสลับภาษาอังกฤษและภาษาไทยหรือไม่? → A: Yes — provide an instant English / Thai (`EN / ไทย`) language switcher in the header across Checkout (`/`), Printable Receipt (`/receipt/[id]`), and Admin Console (`/admin`), defaulting to English (`en`) and persisting the chosen UI locale across page reloads.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Complete Guest Card Payment & Receive Verified Receipt (Priority: P1)

A guest customer visits the checkout page without creating an account, browses or searches/filters a server-priced catalog of at least 100 sample items (`฿10.00`–`฿199.00` THB), selects one item to create or update a dedicated unpaid order priced by the server, enters their cardholder name, receipt email, and card details into isolated secure card fields, submits payment, sees a verification status while confirmation completes, and receives an official payment receipt (including a `"Start New Order"` action) only after the server confirms settlement.

**Why this priority**: Accepting a valid card payment and issuing an accurate, server-confirmed receipt is the core business purpose of the checkout experience.

**Independent Test**: Open the checkout page as a new guest, search/filter the sample catalog (100+ items from `฿10.00` to `฿199.00`), select an item, submit valid cardholder details and an approved test card, observe the `"Verifying payment..."` state, verify that the receipt appears with the transaction reference, selected item amount, card brand, masked last 4 digits (e.g., `**** 4242`), and `"Start New Order"` button only after server-side confirmation completes.

**Acceptance Scenarios**:

1. **Given** a guest opens the checkout page for the first time, **When** the page loads, **Then** the system presents a searchable/filterable catalog of at least 100 server-priced sample items (`฿10.00`–`฿199.00` THB), creates a dedicated unpaid order bound to that guest's session for the selected item, displays the server-determined THB total, and presents the 5 checkout inputs (Cardholder Name, Email, Card Number, Expiration Date `MM/YY`, and CVV).
2. **Given** the guest enters a valid cardholder name (including Thai or Unicode characters, 2–100 characters), a valid email address, and valid card details in the isolated card fields, **When** they submit payment, **Then** the submit action locks to prevent double submission and the interface displays `"Verifying payment..."` while awaiting server-side settlement confirmation.
3. **Given** the payment provider confirms successful settlement to the server, **When** the server records the confirmed status, **Then** the page transitions to the payment receipt displaying the transaction reference, paid THB amount, cardholder name, email, card brand, masked card suffix (`**** 4242` or a safe fallback label if card details are temporarily unavailable), confirmed status, and a `"Start New Order"` button to initiate another unpaid order in the same session.
4. **Given** the customer's browser reports completion locally before server settlement is recorded, **When** the server still shows verification in progress, **Then** the page continues showing the verification state and MUST NOT display a confirmed receipt until the server records confirmation.

---

### User Story 2 - Complete In-Page 3DS Authentication & Recover From Declines or Cancellation (Priority: P2)

A guest customer whose card requires 3D Secure (3DS) verification completes authentication inside an in-page challenge without leaving the checkout page or exposing sensitive parameters in the page address, and if their card is declined or 3DS is canceled, they receive a clear explanation and can try another card on the same order without creating a duplicate charge.

**Why this priority**: Real card payments frequently trigger 3DS challenges or issuer declines; smooth in-page recovery prevents abandoned checkouts and duplicate payments.

**Independent Test**: Submit a test card requiring 3DS authentication to verify the in-page challenge succeeds or cancels cleanly, and submit a declined test card followed by an approved test card on the same order to verify only one completed payment is recorded.

**Acceptance Scenarios**:

1. **Given** the guest submits a card requiring 3DS verification, **When** authentication is triggered, **Then** the challenge opens within the current page without redirecting to an external full-page flow or appending sensitive credentials to the page address.
2. **Given** the guest completes the 3DS challenge successfully, **When** the server receives and records final confirmation, **Then** the checkout displays the verified receipt for that order.
3. **Given** the guest's card is declined or the guest cancels the 3DS challenge, **When** the failure is returned, **Then** the page displays a clear, user-friendly error message without internal system details and keeps the same unpaid order available for retrying with another card.

---

### User Story 3 - Prevent Duplicate Charges & Recover Status After Refresh (Priority: P2)

A guest customer who accidentally clicks pay multiple times, opens concurrent attempts, or refreshes the browser during verification or 3DS authentication is protected from being charged twice and automatically sees the current status of their existing order and payment attempt upon reload.

**Why this priority**: Network delays and accidental double-clicks are common in checkout flows; preventing duplicate charges and recovering state after refresh are essential financial safeguards.

**Independent Test**: Rapidly trigger multiple submit actions for the same order, refresh the page mid-verification or mid-3DS, and verify that at most one active or completed payment exists for the order and that the correct verification, retry, or receipt state is restored after reload.

**Acceptance Scenarios**:

1. **Given** a guest submits payment and clicks the submit control repeatedly, **When** the first submission is in progress, **Then** repeated clicks are blocked on the page and the server ensures at most one active or completed payment is associated with the order.
2. **Given** a guest refreshes the checkout page while payment verification is pending or completed, **When** the page reloads within the same session, **Then** the system restores the existing order and its current server-recorded status (resuming verification, allowing 3DS/card retry, or displaying the confirmed receipt) without starting a second charge.
3. **Given** an order has already been marked as paid, **When** a new payment attempt is requested for that same order, **Then** the system rejects the new payment attempt and preserves the single completed payment record.

---

### User Story 4 - Protect Order & Receipt Privacy Across Guest Sessions (Priority: P3)

Each guest customer's unpaid order, payment status, and receipt are strictly isolated to the guest session that initiated them so another visitor or concurrent test session cannot view, hijack, or pay against someone else's order.

**Why this priority**: Guest checkouts must still protect customer privacy (name, email, masked card summary, and payment state) and prevent cross-session interference.

**Independent Test**: Create an order and complete or initiate payment in Session A, then attempt to inspect or submit payment against that order reference from Session B, verifying Session B is denied access and receives no customer or payment details.

**Acceptance Scenarios**:

1. **Given** Guest A creates an order and obtains a payment reference, **When** Guest B opens the application in a separate session, **Then** Guest B receives their own independent order and cannot view Guest A's payment status or receipt.
2. **Given** Guest B attempts to access Guest A's payment status or resume Guest A's payment attempt, **When** the request is evaluated, **Then** access is denied without revealing Guest A's name, email, masked card metadata, or payment credentials.

---

### User Story 5 - Accessible, Validated, Mobile-Friendly Checkout Experience (Priority: P3)

A guest customer on either desktop or mobile devices sees clear English labels and `฿ THB` pricing in either light or dark color mode following their device preference, receives immediate per-field validation feedback (including Thai and Unicode cardholder names), can navigate through all 5 form fields sequentially by keyboard, and hears validation errors and status updates through assistive technologies.

**Why this priority**: Clear validation and full accessibility across light/dark modes prevent input errors before submission and ensure all customers can complete payment comfortably on any device.

**Independent Test**: Resize to a mobile viewport, test invalid and valid inputs (including Thai names) under both light and dark device preferences, navigate across all 5 inputs using only `Tab` / `Shift+Tab`, and verify error alerts and status changes are exposed to screen readers.

**Acceptance Scenarios**:

1. **Given** a guest enters invalid input (blank or punctuation-only name, name outside 2–100 characters, invalid email, or incomplete/invalid card fields), **When** focus leaves the field or submission is attempted, **Then** inline error messages appear immediately and prevent submission.
2. **Given** a guest enters a Thai or Unicode cardholder name (2–100 characters containing at least one letter), **When** validation runs, **Then** the name is accepted consistently by both the page and the server.
3. **Given** a guest navigates with a keyboard or screen reader on mobile or desktop in either light or dark color mode, **When** moving through Cardholder Name, Email, Card Number, Expiration Date, CVV, and the Pay button, **Then** focus order follows the visual layout cleanly, all labels and isolated card fields remain clearly legible, and validation errors and `"Verifying payment..."` updates are announced to assistive technologies.

---

### User Story 6 - Admin Inspection & Safe Test-Data Reset (Priority: P3)

An administrator signs into a dedicated Admin Dashboard using a server-configured admin password to inspect orders, payment attempts (including status, THB amount, customer name/email, masked card summary, and safe failure codes), and processed webhook events, and—strictly in non-production test environments—can clear test transaction records without deleting the seeded sample catalog.

**Why this priority**: Operators and testers need a fast, safe way to inspect checkout state and reset test data without direct database access, while strictly preventing accidental data deletion in production/live environments.

**Independent Test**: Attempt to access admin endpoints unauthenticated (denied), sign in with the configured admin password, verify created orders/payments/webhook events appear with masked card details (no PAN/CVV/expiry), trigger `"Clear Test Data"` in test mode and verify transactions are cleared while the 100+ catalog items remain, and verify clear attempts are rejected when configured for production/live mode.

**Acceptance Scenarios**:

1. **Given** an unauthenticated visitor opens `/admin` or calls admin APIs, **When** they have not signed in with the admin password, **Then** admin data is withheld and the page presents a password sign-in form.
2. **Given** an administrator signs in with the valid admin password, **When** the Admin Dashboard loads, **Then** it displays summary totals and filterable/searchable lists of orders, payment attempts (masked `brand` + `**** 4242` only, omitting card expiry and any secrets), and webhook events, plus a Sign Out action.
3. **Given** the application is running in non-production test mode, **When** an authenticated administrator confirms `"Clear Test Data"`, **Then** transactional tables (orders, payments, idempotency records, and webhook events) are cleared atomically while the ≥ 100 seeded catalog items remain intact.
4. **Given** the application is configured for production or live payment mode, **When** `"Clear Test Data"` is viewed or requested directly, **Then** the action is hidden/disabled in the UI and unconditionally rejected by the server.

---

### User Story 7 - Print/Download PDF Receipt & Email Receipt with Signed Download Link (Priority: P2)

After a guest customer's payment reaches server-confirmed settlement (`succeeded`), the customer can print or download an official PDF receipt directly from the receipt screen, or trigger an email delivery to their specified receipt email address containing a time-limited signed link to view/download the PDF receipt on any device without exposing raw card numbers, CVV, or card expiration dates.

**Why this priority**: Customers frequently need a portable PDF receipt for reimbursement or record-keeping and want a secure link delivered to their inbox.

**Independent Test**: Complete a confirmed payment, click `"Download PDF"` to verify a valid `application/pdf` receipt downloads containing transaction details and masked card suffix (no PAN/CVV/expiry), click `"Print / Save PDF"`, trigger `"Send Receipt to Email"`, open the returned signed download link in a separate browser context (without the guest session cookie) to confirm access succeeds for that payment only while tampered/unsigned links are rejected (`401`/`403`).

**Acceptance Scenarios**:

1. **Given** a payment is server-confirmed (`succeeded`), **When** the guest views the receipt, **Then** `"Print / Save PDF"`, `"Download PDF"`, and `"Email Receipt"` actions are available.
2. **Given** the guest clicks `"Download PDF"` or opens a valid signed receipt link, **When** the server serves the PDF, **Then** it returns `application/pdf` with `Cache-Control: no-store` containing transaction reference, order item, THB amount, cardholder name, email, masked card brand + last 4 digits (never PAN, CVV, or card expiration date).
3. **Given** an unpaid/unconfirmed payment or an invalid/tampered signed link, **When** a PDF download or email send is requested, **Then** the server rejects the request (`401`/`403`/`409`) without leaking payment data.
4. **Given** the guest clicks `"Email Receipt"`, **When** an outbound email provider is configured (Resend/SMTP), **Then** the server sends the receipt email with the signed download link to the payment's recorded email address; if no outbound email provider is configured in local/test mode, the server returns a safe preview confirmation with the signed download link without failing checkout.

### Edge Cases

- **Rapid double submission / concurrent requests**: System prevents duplicate charges and resolves concurrent attempts on the same order cleanly.
- **Page refresh during verification or 3DS**: Reloading within the same session recovers the active payment state or confirmed receipt without losing ownership or exposing secrets in the page address.
- **Delayed confirmation / verification timeout**: If confirmation takes longer than the active verification window, the interface stops automatic checks, displays `"Payment is still being verified"` with the transaction reference, and provides a `"Check Status Again"` button to re-check server status without charging again.
- **Temporarily unavailable card details on receipt**: If a confirmed receipt is fetched before masked card brand or last 4 digits are populated, the receipt renders a clean fallback label (e.g., `"Card payment"`) and never displays broken placeholder text.
- **Unicode & boundary cardholder names**: Thai characters with combining tone/vowel marks (2–100 characters) are accepted, while empty spaces, symbols-only (`"---"`), or combining-marks-only inputs are rejected identically on client and server.
- **Browser storage & privacy hygiene**: Full card numbers, CVV codes, and temporary payment authorization secrets are never persisted in browser storage, page addresses, or diagnostic logs.
- **Already-paid order**: Attempting to pay an already-paid order again is blocked; the user sees the existing confirmed receipt or can start a new sample order if desired.
- **Unauthorized admin access & production clear protection**: Unauthenticated requests to admin endpoints are denied, repeated failed admin logins are rate-limited, and `"Clear Test Data"` is unconditionally blocked in production or live payment mode even if called directly.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow guest customers to view and complete checkout without registering or signing in.
- **FR-002**: System MUST provide a server-owned catalog of at least 100 sample items priced between `฿10.00` and `฿199.00` THB with search and filter controls, allow selecting one item per order, and determine all item prices and the `THB` currency exclusively on the server while ignoring or rejecting any price or currency values submitted from the browser.
- **FR-003**: System MUST create or retrieve a dedicated unpaid order for the selected catalog item bound to the current guest's session when checkout starts (or when switching an unpaid item before payment confirmation) so concurrent users or repeated runs do not collide on a single shared order.
- **FR-004**: Checkout page MUST present 5 required inputs: Cardholder Name, Receipt Email, Card Number, Expiration Date (`MM/YY`), and CVV.
- **FR-005**: Card Number, Expiration Date, and CVV MUST be collected exclusively through isolated, provider-hosted secure card fields so raw card numbers and CVV codes never enter application state, application servers, logs, or the database.
- **FR-006**: System MUST NOT load third-party analytics, session-replay, or screen-capture tracking scripts on the checkout page.
- **FR-007**: System MUST validate Cardholder Name (trimmed, normalized, 2–100 characters, supporting Thai and Unicode letters/marks, spaces, hyphens, and periods, with at least one letter) and Email (valid format, max 254 characters) using identical rules on both the checkout page and the server, showing immediate inline validation errors.
- **FR-008**: Checkout interface MUST use English as the primary UI language, format amounts clearly in Thai Baht (`฿ THB`), support both light and dark color modes following the user's device preference with legible contrast across all controls and isolated card inputs, adapt cleanly to mobile and desktop screens, support sequential keyboard `Tab` navigation across all 5 inputs, and announce errors and verification status updates to screen readers.
- **FR-009**: System MUST support in-page 3D Secure (3DS) verification without full-page redirects or placing sensitive values in page URLs.
- **FR-010**: When a card is declined or 3DS authentication is canceled, the system MUST display a safe, user-friendly failure message without leaking internal errors and allow the customer to retry with another card on the same unpaid order.
- **FR-011**: System MUST enforce at most one active or completed payment per order at the data storage layer so rapid repeated clicks, concurrent submissions, or page reloads cannot create duplicate charges.
- **FR-012**: System MUST allow a guest customer who refreshes the page mid-payment or after 3DS to recover their current order and payment status within the same session.
- **FR-013**: After submission, the checkout interface MUST display a `"Verifying payment..."` state and MUST only render a confirmed payment receipt once the server confirms and records successful settlement from a verified provider confirmation; if confirmation exceeds the automatic verification window, the interface MUST stop automatic checks, display `"Payment is still being verified"` with the transaction reference, and provide a manual `"Check Status Again"` action that re-checks server status without initiating another charge.
- **FR-014**: The payment receipt MUST display the transaction reference, paid THB amount, full cardholder name and full email (exclusively to the verified owning guest session), card brand, masked card suffix (`****` + last 4 digits, with a clean fallback label if masked card details are temporarily unavailable), and confirmed status, and MUST omit the card expiration date from the receipt view.
- **FR-015**: System MUST restrict access to order details, payment initiation/resumption, and payment receipts strictly to the owning guest session, denying access to other sessions without exposing customer or payment data.
- **FR-016**: System MUST persist only non-sensitive payment metadata (masked card brand, last 4 digits, expiration summary, status, failure code, transaction reference, and payer name/email) and keep all credentials and service secrets out of source code and browser-visible configuration.
- **FR-017**: After a payment reaches server-confirmed settlement, the receipt view MUST provide a `"Start New Order"` action allowing the customer to create a fresh unpaid order from the sample catalog within the same guest session without colliding with the completed order.
- **FR-018**: System MUST provide a dedicated Admin Dashboard (`/admin`) authenticated by a server-side admin password stored strictly outside source code, issuing an isolated authenticated admin session separate from guest sessions, with sign-out support and brute-force rate limiting.
- **FR-019**: Authenticated administrators MUST be able to inspect summary metrics, orders, payment attempts (status, THB amount, cardholder name, email, masked card brand and last 4 digits, failure code, timestamps — never raw PAN, CVV, card expiration date, or temporary authorization secrets), and processed webhook events with status filtering and search.
- **FR-020**: System MUST provide an admin `"Clear Test Data"` action that atomically clears transactional records (orders, payments, idempotency records, and processed webhook events) while preserving the seeded catalog, and MUST fail closed (hidden/disabled in UI and rejected by the server) whenever the environment is production or live payment mode.
- **FR-021**: For server-confirmed (`succeeded`) payments only, the system MUST provide `"Print / Save PDF"` (with print-optimized styling) and `"Download PDF"` actions backed by a server-generated `application/pdf` receipt containing transaction reference, item name, THB amount, cardholder name, email, and masked card summary (`**** 4242` or fallback), strictly omitting PAN, CVV, card expiration date, and `clientSecret`.
- **FR-022**: System MUST support time-limited cryptographically signed receipt download links (HMAC-SHA256 bound to `payment_id`, 7-day TTL, verified with constant-time comparison) so a customer can download or view their confirmed receipt (`/receipt/:id?token=...` and `/api/v1/payments/:id/receipt.pdf?token=...`) from email without requiring the original guest session cookie, while rejecting unsigned, expired, or tampered tokens.
- **FR-023**: System MUST provide an `"Email Receipt"` action (authenticated to the owning guest session, only for `succeeded` payments) that sends the receipt summary and signed download link to the payment's recorded email address via configured outbound email provider (Resend API or SMTP), falling back cleanly to preview mode when no outbound email credentials are configured in test/local environments.
- **FR-024**: System MUST provide an accessible English / Thai (`EN` / `ไทย`) language switcher across the Checkout page, Printable Receipt page, and Admin Console, defaulting to English (`en`), translating all user-facing headings, form labels, inline validation messages, status banners, and receipt labels, and persisting the non-sensitive language preference across page reloads.

### Key Entities

- **Catalog Item**: One of at least 100 server-defined sample items, each with a fixed identifier, name/category for search and filtering, description, and authoritative price between `฿10.00` and `฿199.00` in Thai Baht minor units (satang).
- **Guest Session**: An authenticated, server-verifiable session representing an individual browser guest, used to isolate order ownership and receipt visibility.
- **Order**: A checkout purchase created for a specific guest session from a server-priced catalog item, tracking unpaid versus paid lifecycle status.
- **Payment Attempt**: A single payment authorization and settlement record linked to one order, storing status transitions, duplicate-prevention binding, safe failure code, and non-sensitive masked card metadata (never raw card numbers or CVV).
- **Payment Receipt**: A read-only confirmation view presented to the owning guest session once a payment attempt reaches server-confirmed settlement.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of valid guest checkouts (including Thai/Unicode cardholder names and 3DS-verified cards) complete payment and display a server-confirmed receipt within 15 seconds under normal test-mode conditions.
- **SC-002**: 0 raw card numbers (PAN), CVV codes, or internal authorization secrets ever appear in application storage, page URLs, application logs, or the database across all normal, declined, and error flows.
- **SC-003**: 100% of duplicate-submission tests (rapid repeated clicks, concurrent requests, and mid-flow page refreshes) result in at most 1 completed payment per order.
- **SC-004**: 100% of unauthorized cross-session access attempts to another guest's order or receipt are blocked with zero customer PII or payment details exposed.
- **SC-005**: 100% of invalid input submissions (invalid name lengths, symbols-only names, invalid email formats, incomplete card fields) are caught with accessible inline feedback before payment submission completes.
- **SC-006**: Customers can navigate and complete the entire checkout flow using keyboard-only controls on both desktop and mobile viewports without focus traps or unlabeled fields.
- **SC-007**: 100% of unauthenticated requests to admin endpoints are rejected, authenticated admins can inspect orders/payments/webhooks and clear test data in test mode without removing catalog items, and 100% of clear-data requests under production or live payment configuration are rejected.
- **SC-008**: 100% of confirmed payments can generate a valid `application/pdf` receipt and time-limited signed download link (accessible cross-session with valid token, rejected with invalid/missing token), with 0 raw PAN, CVV, card expiry, or `clientSecret` present in the PDF or email payload.
- **SC-009**: Switching between `EN` and `ไทย` updates all primary UI labels immediately across Checkout, Receipt, and Admin views and persists cleanly across page refresh without storing any sensitive data.

## Assumptions

- **Sample Order Scope**: Version 1 supports selecting one item per order from a server-seeded catalog of at least 100 sample items priced between `฿10.00` and `฿199.00` THB (multi-item shopping carts and quantities > 1 are out of scope for v1); after an order is paid, the `"Start New Order"` action starts a fresh unpaid order in the same session.
- **Receipt Email Scope**: The email entered on the form is validated, displayed on the on-screen receipt, and passed to the payment provider's receipt metadata; building a separate custom outbound email/SMTP service is out of scope for v1.
- **Visual Theme & Language**: Version 1 uses an English primary interface (`฿ THB` currency formatting, Thai/Unicode cardholder names supported) with automatic light and dark modes matching the user's device color-scheme preference.
- **Environment Mode & Hosted Deployment**: All payments in this specification target sandbox/test-mode processing with no real funds captured until production security prerequisites are reviewed; full hosted test-mode deployment configuration and verification instructions are prepared, and live test-mode deployment is executed only after all local verification gates pass and required credentials are provided and confirmed.
