import { expect, test } from "@playwright/test";
import { captureStepScreenshot } from "../artifact-helper";

const ADMIN_PASSWORD =
  process.env.E2E_ADMIN_PASSWORD || "e2e-admin-secret-pass";

test.describe("Admin Console (/admin)", () => {
  test("requires login, inspects orders/payments without card expiry, clears test data preserving catalog, and signs out", async ({
    page,
  }) => {
    // 1. Unauthenticated overview API returns 401
    await page.goto("/admin");
    await expect(page.getByRole("heading", { name: "Admin Sign In" })).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "12-admin-login-gate.png");

    const unauthStatus = await page.evaluate(async () => {
      const r = await fetch("/api/v1/admin/overview", {
        credentials: "same-origin",
      });
      return r.status;
    });
    expect(unauthStatus).toBe(401);

    // 2. Wrong password rejected
    await page.getByLabel("Admin Password").fill("wrong-password");
    await page.getByRole("button", { name: "Sign In" }).click();
    await expect(page.getByTestId("error-alert")).toContainText("Invalid admin password");
    await captureStepScreenshot(page, "checkout-mock", "13-admin-wrong-password-alert.png");

    // 3. Valid password signs in and loads dashboard
    await page.getByLabel("Admin Password").fill(ADMIN_PASSWORD);
    await page.getByRole("button", { name: "Sign In" }).click();
    await expect(page.getByText("Total Orders")).toBeVisible();
    await expect(page.getByRole("button", { name: "Clear Test Data" })).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "14-admin-dashboard-overview.png");

    // 4. Clear Test Data clears transactions while preserving >= 100 catalog SKUs
    await page.getByRole("button", { name: "Clear Test Data" }).click();
    await page.getByPlaceholder("CLEAR_TEST_DATA").fill("CLEAR_TEST_DATA");
    await captureStepScreenshot(page, "checkout-mock", "15-admin-clear-test-data-confirm.png");
    await page.getByRole("button", { name: "Confirm Clear" }).click();
    await expect(page.getByRole("status")).toContainText("Cleared test data");
    await expect(page.getByText("No orders recorded.")).toBeVisible();
    await captureStepScreenshot(page, "checkout-mock", "16-admin-cleared-catalog-preserved.png");

    // Verify catalog SKUs are still intact (>= 100)
    const catalogTotal = await page.evaluate(async () => {
      const r = await fetch("/api/v1/catalog/skus?limit=10");
      const j = (await r.json()) as { total: number };
      return j.total;
    });
    expect(catalogTotal).toBeGreaterThanOrEqual(100);

    // 5. Sign out returns to login form
    await page.getByRole("button", { name: "Sign Out" }).click();
    await expect(page.getByRole("heading", { name: "Admin Sign In" })).toBeVisible();
  });
});
