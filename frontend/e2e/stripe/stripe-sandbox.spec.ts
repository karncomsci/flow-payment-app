import { expect, test, type Page } from "@playwright/test";
import { captureStepScreenshot } from "../artifact-helper";

/**
 * Live Stripe Test Mode Sandbox E2E suite (Profile B: `stripe-test`).
 * Prerequisites:
 *   1. backend/.env.local configured with PAYMENT_GATEWAY_MODE=stripe, STRIPE_SECRET_KEY=sk_test_...,
 *      and STRIPE_WEBHOOK_SECRET=whsec_... from `stripe listen --api-version 2025-02-24.acacia --forward-to http://127.0.0.1:8080/api/v1/webhooks/stripe`
 *   2. frontend/.env.local configured with NEXT_PUBLIC_E2E_MOCK_STRIPE=false and NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY=pk_test_...
 *   3. Local backend (port 8080) and frontend (port 3000) running.
 * Run:
 *   pnpm --dir frontend exec playwright test --project=stripe-test
 */

async function fillStripeSplitElements(
  page: Page,
  cardNumber: string,
  expiry = "1230",
  cvc = "123"
) {
  const numberFrame = page
    .locator('#stripe-card-number iframe[name^="__privateStripeFrame"]')
    .first()
    .contentFrame();
  await numberFrame.locator('input[name="cardnumber"]').fill(cardNumber);

  const expiryFrame = page
    .locator('#stripe-card-expiry iframe[name^="__privateStripeFrame"]')
    .first()
    .contentFrame();
  await expiryFrame.locator('input[name="exp-date"]').fill(expiry);

  const cvcFrame = page
    .locator('#stripe-card-cvc iframe[name^="__privateStripeFrame"]')
    .first()
    .contentFrame();
  const cvcInput = cvcFrame.locator('input[name="cvc"]');
  await cvcInput.fill(cvc);
  await cvcInput.blur();
  await page.waitForTimeout(400);
}

test.describe("Stripe Test Mode Sandbox (stripe-test)", () => {
  test.use({ baseURL: process.env.STRIPE_E2E_BASE_URL || "http://127.0.0.1:3000" });

  test("approved test card (4242...) completes payment via Stripe webhook and renders receipt", async ({
    page,
  }) => {
    await page.goto("/pay");
    await expect(page.getByLabel("Cardholder Name")).toBeVisible();

    await page.getByLabel("Cardholder Name").fill("สมชาย ใจดี");
    await page.getByLabel("Email for Receipt").fill("somchai.sandbox@example.com");
    await fillStripeSplitElements(page, "4242424242424242");
    await captureStepScreenshot(page, "stripe-live", "01-stripe-elements-filled.png");

    await page.getByRole("button", { name: /^Pay ฿/ }).click();
    await expect(page.getByTestId("payment-receipt")).toBeVisible({
      timeout: 25_000,
    });
    await expect(page.getByTestId("payment-receipt")).toContainText("VISA **** 4242");
    await captureStepScreenshot(page, "stripe-live", "02-approved-receipt.png");
  });

  test("declined card (4000 0000 0000 0002) shows safe error and succeeds on retry with 4242...", async ({
    page,
  }) => {
    await page.goto("/pay");
    await page.getByLabel("Cardholder Name").fill("Kanya Sandbox");
    await page.getByLabel("Email for Receipt").fill("kanya.sandbox@example.com");

    await fillStripeSplitElements(page, "4000000000000002");
    await page.getByRole("button", { name: /^Pay ฿/ }).click();
    await expect(page.getByTestId("error-alert")).toBeVisible({ timeout: 15_000 });
    await captureStepScreenshot(page, "stripe-live", "03-stripe-declined-alert.png");

    await fillStripeSplitElements(page, "4242424242424242");
    await page.getByRole("button", { name: /^Pay ฿/ }).click();
    await expect(page.getByTestId("payment-receipt")).toBeVisible({
      timeout: 25_000,
    });
    await captureStepScreenshot(page, "stripe-live", "04-decline-retry-receipt.png");
  });

  test("3DS2 challenge card (4000 0027 6000 3184) completes in-page challenge and renders receipt", async ({
    page,
  }) => {
    await page.goto("/pay");
    await page.getByLabel("Cardholder Name").fill("Nattapong Chaiya");
    await page.getByLabel("Email for Receipt").fill("nattapong.3ds@example.com");

    await fillStripeSplitElements(page, "4000002760003184");
    await page.getByRole("button", { name: /^Pay ฿/ }).click();

    // Locate Stripe's in-page 3DS2 challenge modal iframe and click Complete
    const outerChallenge = page
      .locator('iframe[src*="three-ds-2-challenge"]')
      .first()
      .contentFrame();
    const acsFrame = outerChallenge.locator("iframe").first().contentFrame();
    const completeBtn = acsFrame.getByRole("button", { name: "Complete" });
    await expect(completeBtn).toBeVisible({ timeout: 20_000 });
    await captureStepScreenshot(page, "stripe-live", "05-3ds2-challenge-modal.png");
    await completeBtn.click();

    await expect(page.getByTestId("payment-receipt")).toBeVisible({
      timeout: 25_000,
    });
    await captureStepScreenshot(page, "stripe-live", "06-3ds2-confirmed-receipt.png");
  });
});
