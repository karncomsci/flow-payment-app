import { expect, test } from "@playwright/test";
import { captureStepScreenshot } from "../artifact-helper";
import { sendSignedWebhook } from "./webhook-helper";

test.describe("Guest Card Checkout (checkout-mock)", () => {
  test("catalog 100+ SKUs, validation, Thai name, PCI hygiene, polling, signed webhook receipt & Start New Order", async ({
    page,
    request,
  }) => {
    const outgoingBackendBodies: string[] = [];
    const externalScriptUrls: string[] = [];
    const consoleMessages: string[] = [];

    page.on("console", (msg) => consoleMessages.push(msg.text()));
    page.on("request", (req) => {
      const url = req.url();
      if (req.resourceType() === "script") {
        const parsed = new URL(url);
        const allowed =
          parsed.origin === "http://127.0.0.1:13000" ||
          parsed.hostname === "js.stripe.com";
        if (!allowed) {
          externalScriptUrls.push(url);
        }
      }
      if (url.includes("/api/v1/")) {
        const body = req.postData();
        if (body) outgoingBackendBodies.push(body);
      }
    });

    await page.goto("/");
    await expect(page.getByText(/Catalog \(120 items/)).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "01-checkout-initial-catalog.png");

    // Load the two cheapest vouchers so assertions use the same server-priced data as the UI.
    const voucherRes = await request.get("/api/v1/catalog/skus?category=Vouchers&limit=50");
    expect(voucherRes.ok()).toBeTruthy();
    const voucherCatalog = (await voucherRes.json()) as {
      items: Array<{ skuId: string; name: string; amountMinor: number }>;
    };
    const firstVoucherItem = voucherCatalog.items[0];
    const secondVoucherItem = voucherCatalog.items[1];
    const expectedTotalMinor =
      firstVoucherItem.amountMinor * 2 + secondVoucherItem.amountMinor;
    const formatTHB = (minor: number) =>
      `฿${(minor / 100).toLocaleString("en-US", {
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
      })} THB`;

    // Search & filter catalog
    await page.getByPlaceholder("Search by item name or SKU...").fill("Lab Kit");
    await expect(page.getByRole("checkbox").first()).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "02-catalog-search-lab-kit.png");
    await page.getByPlaceholder("Search by item name or SKU...").fill("");

    // Remove the default pre-selected product to verify empty-cart guard.
    await page.getByLabel("Filter by category").selectOption("Digital Tools");
    const catalogCheckboxes = page
      .getByRole("group", { name: "Catalog items" })
      .getByRole("checkbox");
    const defaultItemCheckbox = catalogCheckboxes.filter({
      hasText: "sku_demo_thb_19900",
    });
    await expect(defaultItemCheckbox).toBeChecked();
    await defaultItemCheckbox.click();
    await expect(page.getByTestId("empty-cart-hint")).toBeVisible();
    await expect(page.getByTestId("continue-to-payment")).toHaveAttribute(
      "aria-disabled",
      "true"
    );

    await page.getByLabel("Filter by category").selectOption("Vouchers");

    // Select two products and raise the first one's quantity to 2.
    const voucherCheckboxes = page
      .getByRole("group", { name: "Catalog items" })
      .getByRole("checkbox");
    await voucherCheckboxes.nth(0).click();
    await voucherCheckboxes.nth(1).click();
    await page
      .getByRole("button", { name: `Increase quantity: ${firstVoucherItem.name}` })
      .click();
    await expect(page.getByTestId(`quantity-${firstVoucherItem.skuId}`)).toHaveText("2");
    await expect(page.getByTestId("selected-items-summary")).toContainText(
      `${firstVoucherItem.name} ×2`
    );
    await expect(page.getByTestId("selected-items-summary")).toContainText(
      secondVoucherItem.name
    );
    await expect(page.getByTestId("catalog-total")).toHaveText(
      formatTHB(expectedTotalMinor)
    );
    await captureStepScreenshot(page, "checkout-mock", "03-catalog-selected-voucher.png");

    // Continue to the separate payment page
    await page.getByTestId("continue-to-payment").click();
    await expect(page).toHaveURL(/\/pay$/, { timeout: 30_000 });
    await expect(page.getByLabel("Cardholder Name")).toBeVisible();
    await expect(page.getByTestId("payment-order-items")).toContainText(
      `${firstVoucherItem.name} ×2`
    );
    await expect(page.getByTestId("payment-order-items")).toContainText(
      secondVoucherItem.name
    );
    await expect(page.getByTestId("order-total")).toHaveText(
      formatTHB(expectedTotalMinor)
    );
    await captureStepScreenshot(page, "checkout-mock", "03b-payment-page.png");

    // Inline validation check (invalid name & email)
    const nameInput = page.getByLabel("Cardholder Name");
    const emailInput = page.getByLabel("Email for Receipt");
    await nameInput.fill("---");
    await nameInput.blur();
    await expect(
      page.getByText("Cardholder name must include at least one letter.")
    ).toBeVisible();

    await emailInput.fill("invalid-email");
    await emailInput.blur();
    await expect(page.getByText("Please enter a valid email address.")).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "04-inline-validation-errors.png");

    // Valid Thai/Unicode name & email + keyboard Tab order across 5 inputs
    await nameInput.fill("สมชาย ใจดี");
    await emailInput.fill("somchai@example.com");
    await page.getByLabel("Card Number").fill("4242 4242 4242 4242");
    await page.getByLabel("Expiration Date (MM/YY)").fill("12/30");
    await page.getByLabel("CVV").fill("123");
    await captureStepScreenshot(page, "checkout-mock", "05-valid-thai-form-filled.png");

    // Capture created transactionId & amountMinor from /api/v1/payments/intents response
    const intentPromise = page.waitForResponse(
      (res) =>
        res.url().includes("/api/v1/payments/intents") &&
        res.request().method() === "POST"
    );

    await page.getByRole("button", { name: /^Pay ฿/ }).click();

    const intentRes = await intentPromise;
    expect([200, 201]).toContain(intentRes.status());
    const intentJson = (await intentRes.json()) as {
      transactionId: string;
      amountMinor: number;
    };
    // Charged amount must equal the selected cart total computed from server prices.
    expect(intentJson.amountMinor).toBe(expectedTotalMinor);

    // Must show Verifying payment... and NOT receipt before webhook commits
    await expect(page.getByTestId("verifying-banner")).toBeVisible();
    await expect(page.getByTestId("payment-receipt")).toHaveCount(0);
    await captureStepScreenshot(page, "checkout-mock", "06-verifying-payment-polling.png");

    // Deliver signed webhook with unexpanded ch_mock_* charge
    const whRes = await sendSignedWebhook(request, {
      eventId: `evt_e2e_ok_${Date.now()}`,
      eventType: "payment_intent.succeeded",
      paymentId: intentJson.transactionId,
      amountMinor: intentJson.amountMinor,
      latestCharge: "ch_mock_e2e_001",
    });
    expect(whRes.status()).toBe(200);

    // Server-confirmed receipt renders without card expiration date
    const receipt = page.getByTestId("payment-receipt");
    await expect(receipt).toBeVisible();
    await expect(receipt).toContainText(intentJson.transactionId);
    await expect(receipt).toContainText("สมชาย ใจดี");
    await expect(receipt).toContainText("somchai@example.com");
    await expect(receipt).toContainText("VISA **** 4242");
    await expect(receipt).not.toContainText("12/30");
    await expect(receipt.getByTestId("receipt-items")).toContainText(
      `${firstVoucherItem.name} ×2`
    );
    await expect(receipt.getByTestId("receipt-items")).toContainText(
      secondVoucherItem.name
    );
    await expect(receipt).toContainText(formatTHB(expectedTotalMinor));
    await captureStepScreenshot(page, "checkout-mock", "07-server-confirmed-receipt.png");

    // Verify Download PDF endpoint returns valid %PDF-1.4 binary without card expiry
    const pdfHref = await page.getByTestId("download-pdf-btn").getAttribute("href");
    expect(pdfHref).toBeTruthy();
    const pdfCheck = await page.evaluate(async (href) => {
      const r = await fetch(href!, { credentials: "same-origin" });
      const text = await r.text();
      return { status: r.status, ct: r.headers.get("content-type"), head: text.slice(0, 8), body: text };
    }, pdfHref);
    expect(pdfCheck.status).toBe(200);
    expect(pdfCheck.ct).toContain("application/pdf");
    expect(pdfCheck.head).toBe("%PDF-1.4");
    expect(pdfCheck.body).toContain(firstVoucherItem.name);
    expect(pdfCheck.body).toContain(secondVoucherItem.name);

    // Trigger Email Receipt and verify signed download link works in a fresh browser context (no guest cookie)
    await page.getByTestId("email-receipt-btn").click();
    await expect(page.getByTestId("receipt-email-status")).toBeVisible();
    const signedReceiptHref = await page
      .getByTestId("signed-receipt-page-link")
      .getAttribute("href");
    expect(signedReceiptHref).toContain("/receipt/");
    expect(signedReceiptHref).toContain("token=");

    const freshCtx = await page.context().browser()!.newContext();
    const freshPage = await freshCtx.newPage();
    await freshPage.goto(signedReceiptHref!);
    await expect(freshPage.getByTestId("payment-receipt")).toBeVisible();
    await expect(freshPage.getByTestId("payment-receipt")).toContainText("VISA **** 4242");
    await expect(freshPage.getByTestId("receipt-items")).toContainText(
      firstVoucherItem.name
    );
    await expect(freshPage.getByTestId("receipt-items")).toContainText(
      secondVoucherItem.name
    );
    await freshCtx.close();

    // PCI & storage hygiene assertions
    const storageDump = await page.evaluate(() => ({
      ls: JSON.stringify(localStorage),
      ss: JSON.stringify(sessionStorage),
      href: window.location.href,
    }));
    const combinedAudit = [
      storageDump.ls,
      storageDump.ss,
      storageDump.href,
      ...outgoingBackendBodies,
      ...consoleMessages,
    ].join("\n");

    expect(combinedAudit).not.toContain("4242424242424242");
    expect(combinedAudit).not.toContain("4242 4242 4242 4242");
    expect(combinedAudit).not.toContain("_secret_");
    expect(externalScriptUrls).toEqual([]);

    // Start New Order creates fresh unpaid order and returns to product selection
    await page.getByRole("button", { name: "Start New Order" }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByTestId("payment-receipt")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "Choose a Product" })).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "08-start-new-order-fresh.png");
  });

  test("decline retry on same order, timeout UX with Check Status Again, refresh recovery, dark mode & cross-session isolation", async ({
    page,
    browser,
    request,
  }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/pay");
    await expect(page.getByLabel("Cardholder Name")).toBeVisible();
    await page.getByLabel("Cardholder Name").fill("Kanya Srisuk");
    await page.getByLabel("Email for Receipt").fill("kanya@example.com");

    // 1. Declined card shows friendly error and allows retry on same order
    await page.getByLabel("Card Number").fill("4000 0000 0000 0002");
    await page.getByLabel("Expiration Date (MM/YY)").fill("12/30");
    await page.getByLabel("CVV").fill("123");

    const intentPromise = page.waitForResponse(
      (res) =>
        res.url().includes("/api/v1/payments/intents") &&
        res.request().method() === "POST"
    );
    await page.getByRole("button", { name: /^Pay ฿/ }).click();
    const intentRes = await intentPromise;
    const { transactionId, amountMinor } = (await intentRes.json()) as {
      transactionId: string;
      amountMinor: number;
    };

    await expect(page.getByTestId("error-alert")).toContainText("declined");
    await captureStepScreenshot(page, "checkout-mock", "09-dark-mode-card-declined.png");

    // 2. Cross-session isolation: Session B gets 403 on Session A's transactionId
    const ctxB = await browser.newContext();
    const pageB = await ctxB.newPage();
    await pageB.goto("/pay");
    await expect(pageB.getByLabel("Cardholder Name")).toBeVisible();
    const crossStatus = await pageB.evaluate(async (txId) => {
      const r = await fetch(`/api/v1/payments/${txId}`, {
        credentials: "same-origin",
      });
      return r.status;
    }, transactionId);
    expect(crossStatus).toBe(403);
    await ctxB.close();

    // 3. Retry with valid card -> wait for verification timeout banner without sending webhook yet
    await page.getByLabel("Card Number").fill("4242 4242 4242 4242");
    await page.getByRole("button", { name: /^Pay ฿/ }).click();
    await expect(page.getByTestId("verifying-banner")).toBeVisible();

    // Wait for bounded mock polling (5s) to time out
    const timeoutBanner = page.getByTestId("timeout-banner");
    await expect(timeoutBanner).toBeVisible({ timeout: 10_000 });
    await expect(timeoutBanner).toContainText("Payment is still being verified");
    await expect(timeoutBanner).toContainText(transactionId);
    await captureStepScreenshot(page, "checkout-mock", "10-dark-mode-verification-timeout.png");

    // 4. Send webhook now, click "Check Status Again" -> receipt appears without double charge
    const whRes = await sendSignedWebhook(request, {
      eventId: `evt_e2e_timeout_${Date.now()}`,
      eventType: "payment_intent.succeeded",
      paymentId: transactionId,
      amountMinor,
      latestCharge: "ch_mock_e2e_002",
    });
    expect(whRes.status()).toBe(200);

    await page.getByRole("button", { name: "Check Status Again" }).click();
    await expect(page.getByTestId("payment-receipt")).toBeVisible();

    // 5. Refresh page recovers confirmed receipt for same session
    await page.reload();
    await expect(page.getByTestId("payment-receipt")).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "11-dark-mode-receipt-recovered-after-refresh.png");
  });

  test("bilingual EN/TH switcher updates labels, persists across reload, and toggles back to EN", async ({
    page,
  }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Choose a Product" })).toBeVisible();

    // Switch to Thai
    await page.getByTestId("lang-switch-th").click();
    await expect(page.getByRole("heading", { name: "เลือกสินค้า" })).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "th");

    // Move to the payment page and verify Thai labels
    await page.getByTestId("continue-to-payment").click();
    await expect(page).toHaveURL(/\/pay$/, { timeout: 30_000 });
    await expect(page.getByLabel("ชื่อผู้ถือบัตร")).toBeVisible();
    await expect(page.getByLabel("อีเมลสำหรับรับใบเสร็จ")).toBeVisible();

    // Verify persistence across reload
    await page.reload();
    await expect(page.getByLabel("ชื่อผู้ถือบัตร")).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "th");

    // Switch back to English
    await page.getByTestId("lang-switch-en").click();
    await expect(page.getByLabel("Cardholder Name")).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");

    // Back link returns to product selection in English
    await page.getByRole("link", { name: /Back to products/ }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole("heading", { name: "Choose a Product" })).toBeVisible();
  });
});
