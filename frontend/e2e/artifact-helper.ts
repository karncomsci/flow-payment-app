import fs from "fs";
import path from "path";
import type { Page } from "@playwright/test";

export const recordingsRoot = process.env.RECORD_ARTIFACTS_DIR
  ? path.resolve(process.env.RECORD_ARTIFACTS_DIR)
  : path.resolve(__dirname, "../../test-recordings");

export async function captureStepScreenshot(
  page: Page,
  suite: "checkout-mock" | "stripe-live",
  stepFileName: string
): Promise<void> {
  if (process.env.RECORD_ARTIFACTS !== "1") {
    return;
  }
  const dir = path.join(recordingsRoot, "screenshots", suite);
  fs.mkdirSync(dir, { recursive: true });
  await page.screenshot({
    path: path.join(dir, stepFileName),
    fullPage: false,
  });
}
