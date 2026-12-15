"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import type { PaymentAdapterContextValue } from "@/components/payment/StripeElementsProvider";
import {
  ApiClientError,
  createPaymentIntent,
  fetchPaymentStatus,
  generateIdempotencyKey,
} from "@/lib/api-client";
import { pollPaymentUntilSettled } from "@/lib/polling";
import {
  normalizeCardholderName,
  validateCardholderName,
  validateEmail,
} from "@/lib/validation";
import {
  formatTHB,
  type CheckoutSessionResponse,
  type PaymentStatusResponse,
} from "@/types/payment";

interface CheckoutFormProps {
  adapter: PaymentAdapterContextValue;
  order: CheckoutSessionResponse;
  initialTransactionId: string | null;
  onPaymentConfirmed: (receipt: PaymentStatusResponse) => void;
}

export function CheckoutForm({
  adapter,
  order,
  initialTransactionId,
  onPaymentConfirmed,
}: CheckoutFormProps) {
  const [cardholderName, setCardholderName] = useState("");
  const [email, setEmail] = useState("");
  const [nameError, setNameError] = useState<string | null>(null);
  const [emailError, setEmailError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);

  const [submitting, setSubmitting] = useState(false);
  const [verifying, setVerifying] = useState(false);
  const [timedOutTxId, setTimedOutTxId] = useState<string | null>(null);
  const [checkingAgain, setCheckingAgain] = useState(false);

  // Kept strictly in memory (never persisted to localStorage, sessionStorage, or URL).
  const activeIdempotencyKeyRef = useRef<string | null>(null);
  const pollAbortRef = useRef<AbortController | null>(null);
  const inFlightLockRef = useRef(false);

  // Reset per-order in-memory state when a fresh order is started.
  useEffect(() => {
    activeIdempotencyKeyRef.current = null;
    setFormError(null);
    setTimedOutTxId(null);
    setVerifying(false);
    setSubmitting(false);
    inFlightLockRef.current = false;
  }, [order.orderId]);

  // Recover active payment status on page reload.
  useEffect(() => {
    if (!initialTransactionId) return;
    let cancelled = false;

    const recover = async () => {
      try {
        const status = await fetchPaymentStatus(initialTransactionId);
        if (cancelled) return;
        if (status.status === "succeeded") {
          onPaymentConfirmed(status);
          return;
        }
        if (status.status === "requires_payment_method") {
          if (status.failureMessage) {
            setFormError(status.failureMessage);
          }
          if (status.cardholderName) setCardholderName(status.cardholderName);
          if (status.email) setEmail(status.email);
          return;
        }
        if (
          status.status === "creating" ||
          status.status === "processing" ||
          status.status === "requires_action"
        ) {
          setVerifying(true);
          const ac = new AbortController();
          pollAbortRef.current = ac;
          const pollRes = await pollPaymentUntilSettled({
            transactionId: initialTransactionId,
            maxDurationMs: adapter.isMock ? 6000 : 12000,
            signal: ac.signal,
          });
          if (cancelled) return;
          setVerifying(false);
          if (pollRes.latest?.status === "succeeded") {
            onPaymentConfirmed(pollRes.latest);
          } else if (pollRes.latest?.failureMessage) {
            setFormError(pollRes.latest.failureMessage);
          } else if (pollRes.timedOut) {
            setTimedOutTxId(initialTransactionId);
          }
        }
      } catch {
        // Ignore recovery errors if session reset
      }
    };

    void recover();
    return () => {
      cancelled = true;
      pollAbortRef.current?.abort();
    };
  }, [initialTransactionId, adapter.isMock, onPaymentConfirmed]);

  const runPolling = async (txId: string) => {
    setVerifying(true);
    setTimedOutTxId(null);
    pollAbortRef.current?.abort();
    const ac = new AbortController();
    pollAbortRef.current = ac;

    const res = await pollPaymentUntilSettled({
      transactionId: txId,
      maxDurationMs: adapter.isMock ? 5000 : 12000,
      signal: ac.signal,
    });

    setVerifying(false);
    if (res.latest?.status === "succeeded") {
      onPaymentConfirmed(res.latest);
      return;
    }
    if (res.latest?.failureMessage) {
      setFormError(res.latest.failureMessage);
      return;
    }
    if (res.latest?.status === "canceled" || res.latest?.status === "failed") {
      setFormError("Payment was canceled or failed. Please try again with another card.");
      return;
    }
    if (res.timedOut) {
      setTimedOutTxId(txId);
    }
  };

  const handleCheckStatusAgain = async () => {
    if (!timedOutTxId || checkingAgain) return;
    setCheckingAgain(true);
    setFormError(null);
    try {
      const latest = await fetchPaymentStatus(timedOutTxId);
      if (latest.status === "succeeded") {
        setTimedOutTxId(null);
        onPaymentConfirmed(latest);
      } else if (latest.failureMessage) {
        setTimedOutTxId(null);
        setFormError(latest.failureMessage);
      } else {
        await runPolling(timedOutTxId);
      }
    } catch {
      setFormError("Unable to check payment status right now. Please try again.");
    } finally {
      setCheckingAgain(false);
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (inFlightLockRef.current || submitting || verifying) return;

    const nErr = validateCardholderName(cardholderName);
    const eErr = validateEmail(email);
    setNameError(nErr);
    setEmailError(eErr);
    setFormError(null);

    if (nErr || eErr) {
      return;
    }

    if (
      !adapter.cardState.numberComplete ||
      !adapter.cardState.expiryComplete ||
      !adapter.cardState.cvcComplete
    ) {
      setFormError("Please complete all card details (card number, expiration date, and CVV).");
      return;
    }

    inFlightLockRef.current = true;
    setSubmitting(true);

    try {
      if (!activeIdempotencyKeyRef.current) {
        activeIdempotencyKeyRef.current = generateIdempotencyKey();
      }

      const normName = normalizeCardholderName(cardholderName);
      const normEmail = email.trim().toLowerCase();

      const intent = await createPaymentIntent(
        {
          orderId: order.orderId,
          cardholderName: normName,
          email: normEmail,
        },
        activeIdempotencyKeyRef.current
      );

      if (intent.status === "succeeded") {
        const latest = await fetchPaymentStatus(intent.transactionId);
        if (latest.status === "succeeded") {
          onPaymentConfirmed(latest);
          return;
        }
      }

      if (!intent.clientSecret) {
        await runPolling(intent.transactionId);
        return;
      }

      const confirmRes = await adapter.confirmCardPayment({
        clientSecret: intent.clientSecret,
        cardholderName: normName,
        email: normEmail,
      });

      if (confirmRes.errorMessage) {
        // Card declined or 3DS canceled: stay on same order so user can retry with another card.
        activeIdempotencyKeyRef.current = generateIdempotencyKey();
        setFormError(confirmRes.errorMessage);
        return;
      }

      // Never render receipt from browser callback alone — poll until server confirms settlement.
      await runPolling(intent.transactionId);
    } catch (err) {
      if (err instanceof ApiClientError) {
        if (err.fields?.cardholderName) setNameError(err.fields.cardholderName);
        if (err.fields?.email) setEmailError(err.fields.email);
        setFormError(err.message);
      } else {
        setFormError("Unable to process payment right now. Please try again.");
      }
    } finally {
      setSubmitting(false);
      inFlightLockRef.current = false;
    }
  };

  const fieldsDisabled = submitting || verifying;

  return (
    <section
      aria-label="Payment Details"
      className="rounded-2xl border border-border bg-surface p-6 shadow-sm"
    >
      <div className="mb-5 flex flex-wrap items-baseline justify-between gap-2 border-b border-border pb-4">
        <div>
          <h2 className="text-lg font-semibold text-foreground">
            2. Payment Details
          </h2>
          <p className="text-sm text-muted">{order.itemName}</p>
        </div>
        <div className="text-right">
          <p className="text-xs uppercase tracking-wide text-muted">Total Due</p>
          <p className="text-xl font-bold text-foreground" data-testid="order-total">
            {formatTHB(order.amountMinor)}
          </p>
        </div>
      </div>

      {verifying && (
        <div
          role="status"
          aria-live="polite"
          data-testid="verifying-banner"
          className="mb-5 flex items-center gap-3 rounded-xl border border-primary/40 bg-primary/10 px-4 py-3 text-sm font-medium text-foreground"
        >
          <span className="inline-block h-4 w-4 animate-spin rounded-full border-2 border-primary border-t-transparent" />
          <span>Verifying payment...</span>
        </div>
      )}

      {timedOutTxId && !verifying && (
        <div
          role="status"
          aria-live="polite"
          data-testid="timeout-banner"
          className="mb-5 space-y-3 rounded-xl border border-warning/40 bg-warning-surface p-4 text-sm text-warning"
        >
          <p className="font-semibold">Payment is still being verified</p>
          <p className="text-xs">
            Transaction reference:{" "}
            <span className="font-mono font-medium">{timedOutTxId}</span>. Do
            not submit your card again — check the server status below.
          </p>
          <button
            type="button"
            disabled={checkingAgain}
            onClick={handleCheckStatusAgain}
            className="rounded-lg bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground transition hover:bg-primary-hover disabled:opacity-60"
          >
            {checkingAgain ? "Checking..." : "Check Status Again"}
          </button>
        </div>
      )}

      <div className="mb-4">
        <ErrorAlert message={formError} />
      </div>

      <form onSubmit={handleSubmit} noValidate className="space-y-4">
        <div>
          <label
            htmlFor="cardholder-name"
            className="mb-1.5 block text-sm font-medium text-foreground"
          >
            Cardholder Name
          </label>
          <input
            id="cardholder-name"
            name="cardholderName"
            type="text"
            autoComplete="cc-name"
            required
            disabled={fieldsDisabled}
            value={cardholderName}
            onChange={(e) => {
              setCardholderName(e.target.value);
              if (nameError) setNameError(validateCardholderName(e.target.value));
            }}
            onBlur={() => setNameError(validateCardholderName(cardholderName))}
            placeholder="Somchai Jaidee / สมชาย ใจดี"
            aria-invalid={Boolean(nameError)}
            aria-describedby={nameError ? "cardholder-name-error" : undefined}
            className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
          />
          {nameError && (
            <p
              id="cardholder-name-error"
              role="alert"
              className="mt-1 text-xs text-danger"
            >
              {nameError}
            </p>
          )}
        </div>

        <div>
          <label
            htmlFor="receipt-email"
            className="mb-1.5 block text-sm font-medium text-foreground"
          >
            Email for Receipt
          </label>
          <input
            id="receipt-email"
            name="email"
            type="email"
            autoComplete="email"
            required
            disabled={fieldsDisabled}
            value={email}
            onChange={(e) => {
              setEmail(e.target.value);
              if (emailError) setEmailError(validateEmail(e.target.value));
            }}
            onBlur={() => setEmailError(validateEmail(email))}
            placeholder="somchai@example.com"
            aria-invalid={Boolean(emailError)}
            aria-describedby={emailError ? "receipt-email-error" : undefined}
            className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
          />
          {emailError && (
            <p
              id="receipt-email-error"
              role="alert"
              className="mt-1 text-xs text-danger"
            >
              {emailError}
            </p>
          )}
        </div>

        {adapter.renderCardFields(fieldsDisabled)}

        <button
          type="submit"
          disabled={fieldsDisabled || !adapter.ready}
          className="mt-2 w-full rounded-xl bg-primary px-5 py-3 text-sm font-semibold text-primary-foreground shadow-sm transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 disabled:cursor-not-allowed disabled:opacity-60"
        >
          {submitting
            ? "Submitting..."
            : verifying
              ? "Verifying payment..."
              : `Pay ${formatTHB(order.amountMinor)}`}
        </button>

        <p className="text-center text-xs text-muted">
          Card details are collected securely via isolated payment fields. Full
          card numbers and CVV are never stored by this application.
        </p>
      </form>
    </section>
  );
}
