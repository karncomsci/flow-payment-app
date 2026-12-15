import fs from "fs";
import path from "path";
import type { Page } from "@playwright/test";

export async function captureStepScreenshot(
  page: Page,
  suite: "checkout-mock" | "stripe-live",
  stepFileName: string
): Promise<void> {
  if (process.env.RECORD_ARTIFACTS !== "1") {
    return;
  }
  const dir = path.resolve(process.cwd(), "..", "test-recordings", "screenshots", suite);
  fs.mkdirSync(dir, { recursive: true });
  await page.screenshot({
    path: path.join(dir, stepFileName),
    fullPage: false,
  });
}
