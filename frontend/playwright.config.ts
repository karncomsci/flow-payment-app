import { defineConfig, devices } from "@playwright/test";
import path from "node:path";
import { recordingsRoot } from "./e2e/artifact-helper";

const isStripeTestRun = process.env.PLAYWRIGHT_STRIPE_TEST === "1";
const recordArtifacts = process.env.RECORD_ARTIFACTS === "1";
const outputSubdir = isStripeTestRun ? "stripe-live" : "checkout-mock";

const TEST_WEBHOOK_SECRET =
  process.env.E2E_WEBHOOK_SECRET || "whsec_e2e_mock_secret_0123456789abcdef";
const TEST_ADMIN_PASSWORD =
  process.env.E2E_ADMIN_PASSWORD || "e2e-admin-secret-pass";
const TEST_DB_URL =
  process.env.E2E_DATABASE_URL ||
  "postgres://postgres:postgres@127.0.0.1:5433/flow_payment_test?sslmode=disable";

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 90_000,
  expect: { timeout: 10_000 },
  outputDir: recordArtifacts
    ? path.join(recordingsRoot, `raw-${outputSubdir}`)
    : "./test-results",
  reporter: recordArtifacts
    ? [
        ["list"],
        [
          "html",
          {
            open: "never",
            outputFolder: path.join(recordingsRoot, `html-report-${outputSubdir}`),
          },
        ],
      ]
    : [["list"]],
  use: {
    baseURL: "http://127.0.0.1:13000",
    trace: "retain-on-failure",
    ...(recordArtifacts
      ? {
          viewport: { width: 1280, height: 720 },
          video: { mode: "on", size: { width: 1280, height: 720 } },
          screenshot: "on",
          launchOptions: { slowMo: 150 },
        }
      : {}),
  },
  projects: [
    {
      name: "checkout-mock",
      testMatch: /mock\/.*\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
    },
    ...(isStripeTestRun
      ? [
          {
            name: "stripe-test",
            testMatch: /stripe\/.*\.spec\.ts/,
            use: { ...devices["Desktop Chrome"] },
          },
        ]
      : []),
  ],
  webServer: isStripeTestRun
    ? undefined
    : [
        {
          command: "go run ./cmd/localserver",
          cwd: "../backend",
          url: "http://127.0.0.1:18080/health",
          reuseExistingServer: false,
          timeout: 60_000,
          env: {
            ...process.env,
            APP_ENV: "test",
            PORT: "18080",
            DATABASE_URL: TEST_DB_URL,
            PAYMENT_GATEWAY_MODE: "mock",
            STRIPE_WEBHOOK_SECRET: TEST_WEBHOOK_SECRET,
            CHECKOUT_SESSION_SECRET: "e2e-test-session-secret-at-least-32-bytes-long",
            ADMIN_PASSWORD: TEST_ADMIN_PASSWORD,
            ALLOWED_ORIGINS: "http://127.0.0.1:13000,http://localhost:13000",
            RATE_LIMIT_MAX_PER_MIN: "300",
          },
        },
        {
          command: "node node_modules/next/dist/bin/next dev --hostname 127.0.0.1 --port 13000",
          cwd: ".",
          url: "http://127.0.0.1:13000",
          reuseExistingServer: false,
          timeout: 90_000,
          env: {
            ...process.env,
            NEXT_PUBLIC_E2E_MOCK_STRIPE: "true",
            NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY: "pk_test_mock_only",
            BACKEND_API_ORIGIN: "http://127.0.0.1:18080",
          },
        },
      ],
});
