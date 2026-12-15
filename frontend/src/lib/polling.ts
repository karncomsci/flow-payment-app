import { fetchPaymentStatus } from "@/lib/api-client";
import type { PaymentStatusResponse } from "@/types/payment";

export interface PollPaymentOptions {
  transactionId: string;
  maxDurationMs?: number;
  initialDelayMs?: number;
  maxDelayMs?: number;
  signal?: AbortSignal;
  onUpdate?: (status: PaymentStatusResponse) => void;
}

export interface PollPaymentResult {
  timedOut: boolean;
  latest: PaymentStatusResponse | null;
}

function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException("Aborted", "AbortError"));
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      reject(new DOMException("Aborted", "AbortError"));
    };
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

/**
 * Polls GET /api/v1/payments/:id with bounded exponential backoff across all non-terminal states
 * until server-confirmed `succeeded`, terminal `canceled`/`failed`, or `requires_payment_method` with failureMessage,
 * or until maxDurationMs expires.
 */
export async function pollPaymentUntilSettled(
  opts: PollPaymentOptions
): Promise<PollPaymentResult> {
  const maxDurationMs = opts.maxDurationMs ?? 12000;
  const maxDelayMs = opts.maxDelayMs ?? 2000;
  let delayMs = opts.initialDelayMs ?? 400;
  const deadline = Date.now() + maxDurationMs;

  let latest: PaymentStatusResponse | null = null;

  while (Date.now() < deadline) {
    if (opts.signal?.aborted) {
      return { timedOut: false, latest };
    }

    try {
      latest = await fetchPaymentStatus(opts.transactionId);
      opts.onUpdate?.(latest);

      if (
        latest.status === "succeeded" ||
        latest.status === "canceled" ||
        latest.status === "failed"
      ) {
        return { timedOut: false, latest };
      }
      if (latest.status === "requires_payment_method" && latest.failureMessage) {
        return { timedOut: false, latest };
      }
    } catch {
      // Continue polling within bounded window on transient network errors
    }

    const remaining = deadline - Date.now();
    if (remaining <= 0) {
      break;
    }
    try {
      await sleep(Math.min(delayMs, remaining), opts.signal);
    } catch {
      return { timedOut: false, latest };
    }
    delayMs = Math.min(Math.round(delayMs * 1.5), maxDelayMs);
  }

  return { timedOut: true, latest };
}
