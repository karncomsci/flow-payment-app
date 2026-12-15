import crypto from "crypto";
import type { APIRequestContext } from "@playwright/test";

export const PINNED_STRIPE_API_VERSION = "2025-02-24.acacia";
export const E2E_WEBHOOK_SECRET =
  process.env.E2E_WEBHOOK_SECRET || "whsec_e2e_mock_secret_0123456789abcdef";
export const E2E_BACKEND_URL = "http://127.0.0.1:18080";

export function signStripePayload(rawBody: string, secret = E2E_WEBHOOK_SECRET): string {
  const ts = Math.floor(Date.now() / 1000);
  const sig = crypto
    .createHmac("sha256", secret)
    .update(`${ts}.${rawBody}`, "utf8")
    .digest("hex");
  return `t=${ts},v1=${sig}`;
}

export async function sendSignedWebhook(
  request: APIRequestContext,
  opts: {
    eventId: string;
    eventType:
      | "payment_intent.succeeded"
      | "payment_intent.payment_failed"
      | "payment_intent.processing"
      | "payment_intent.canceled";
    paymentId: string;
    stripeIntentId?: string;
    amountMinor: number;
    amountReceived?: number;
    appEnv?: string;
    latestCharge?: string;
  }
) {
  const nowSec = Math.floor(Date.now() / 1000);
  const piObj: Record<string, unknown> = {
    id: opts.stripeIntentId || `pi_mock_e2e_${opts.paymentId.slice(0, 8)}`,
    object: "payment_intent",
    amount: opts.amountMinor,
    amount_received:
      opts.amountReceived ??
      (opts.eventType === "payment_intent.succeeded" ? opts.amountMinor : 0),
    currency: "thb",
    livemode: false,
    metadata: {
      payment_id: opts.paymentId,
      app_env: opts.appEnv || "test",
    },
  };
  if (opts.latestCharge) {
    piObj.latest_charge = opts.latestCharge;
  }
  if (opts.eventType === "payment_intent.payment_failed") {
    piObj.last_payment_error = {
      code: "card_declined",
      decline_code: "card_declined",
    };
  }

  const eventPayload = {
    id: opts.eventId,
    object: "event",
    api_version: PINNED_STRIPE_API_VERSION,
    created: nowSec,
    livemode: false,
    type: opts.eventType,
    data: {
      object: piObj,
    },
  };

  const rawBody = JSON.stringify(eventPayload);
  const signature = signStripePayload(rawBody);

  return request.post(`${E2E_BACKEND_URL}/api/v1/webhooks/stripe`, {
    data: rawBody,
    headers: {
      "Content-Type": "application/json",
      "Stripe-Signature": signature,
    },
  });
}
