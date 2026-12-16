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
import { translateValidationMessage, useLanguage } from "@/lib/i18n";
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
  const { locale, t } = useLanguage();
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

  useEffect(() => {
    activeIdempotencyKeyRef.current = null;
    setFormError(null);
    setTimedOutTxId(null);
    setVerifying(false);
    setSubmitting(false);
    inFlightLockRef.current = false;
  }, [order.orderId]);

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
        activeIdempotencyKeyRef.current = generateIdempotencyKey();
        setFormError(confirmRes.errorMessage);
        return;
      }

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
      className="rounded-2xl border border-border bg-surface p-6 shadow-md lg:sticky lg:top-24"
    >
      {/* Selected Order Summary Banner */}
      <div className="mb-6 rounded-xl border border-primary/20 bg-surface-subtle p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <span className="inline-flex items-center rounded-full bg-surface px-2.5 py-0.5 text-[11px] font-semibold text-primary">
              {t.step2Badge}
            </span>
            {order.items.length > 0 ? (
              <ul className="mt-2.5 space-y-1.5" data-testid="payment-order-items">
                {order.items.map((item) => (
                  <li
                    key={item.skuId}
                    className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 text-sm"
                  >
                    <span className="min-w-0 font-semibold text-foreground">
                      {item.name}{" "}
                      <span className="font-normal text-muted">×{item.quantity}</span>
                    </span>
                    <span className="font-mono text-xs tabular-nums text-muted">
                      {formatTHB(item.lineAmountMinor)}
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <div className="mt-1.5 min-w-0">
                <h2 className="truncate text-lg font-bold text-foreground">
                  {order.itemName}
                </h2>
                <p className="font-mono text-xs text-muted">{order.skuId}</p>
              </div>
            )}
          </div>
          <div className="shrink-0 text-right">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-muted">
              {t.totalDue}
            </p>
            <p
              className="mt-0.5 text-2xl font-extrabold tracking-tight text-primary"
              data-testid="order-total"
            >
              {formatTHB(order.amountMinor)}
            </p>
          </div>
        </div>
      </div>

      {verifying && (
        <div
          role="status"
          aria-live="polite"
          data-testid="verifying-banner"
          className="mb-5 flex items-center gap-3 rounded-xl border border-primary/30 bg-surface-subtle px-4 py-3.5 text-sm font-semibold text-primary"
        >
          <span className="inline-block h-4 w-4 animate-spin rounded-full border-2 border-primary border-t-transparent" />
          <span>{t.verifyingPayment}</span>
        </div>
      )}

      {timedOutTxId && !verifying && (
        <div
          role="status"
          aria-live="polite"
          data-testid="timeout-banner"
          className="mb-5 space-y-3 rounded-xl border border-warning/40 bg-warning-surface p-4 text-sm text-warning"
        >
          <p className="font-semibold">{t.timeoutTitle}</p>
          <p className="text-xs leading-relaxed">
            {t.timeoutBodyPrefix}{" "}
            <span className="font-mono font-semibold">{timedOutTxId}</span>
            {t.timeoutBodySuffix}
          </p>
          <button
            type="button"
            disabled={checkingAgain}
            onClick={handleCheckStatusAgain}
            className="rounded-lg bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground transition hover:bg-primary-hover disabled:opacity-60"
          >
            {checkingAgain ? t.checking : t.checkStatusAgain}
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
            className="mb-1.5 block text-sm font-semibold text-foreground"
          >
            {t.cardholderNameLabel}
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
            className="h-11 w-full rounded-xl border border-border bg-background px-4 text-sm text-foreground placeholder:text-muted transition focus:border-primary focus:bg-surface focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-60"
          />
          {nameError && (
            <p
              id="cardholder-name-error"
              role="alert"
              className="mt-1.5 text-xs font-medium text-danger"
            >
              {translateValidationMessage(nameError, locale)}
            </p>
          )}
        </div>

        <div>
          <label
            htmlFor="receipt-email"
            className="mb-1.5 block text-sm font-semibold text-foreground"
          >
            {t.emailLabel}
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
            className="h-11 w-full rounded-xl border border-border bg-background px-4 text-sm text-foreground placeholder:text-muted transition focus:border-primary focus:bg-surface focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-60"
          />
          {emailError && (
            <p
              id="receipt-email-error"
              role="alert"
              className="mt-1.5 text-xs font-medium text-danger"
            >
              {translateValidationMessage(emailError, locale)}
            </p>
          )}
        </div>

        {adapter.renderCardFields(fieldsDisabled)}

        <button
          type="submit"
          disabled={fieldsDisabled || !adapter.ready}
          className="mt-3 h-12 w-full rounded-xl bg-primary px-6 text-sm font-bold text-primary-foreground shadow-lg shadow-primary/25 transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-60"
        >
          {submitting
            ? t.submitting
            : verifying
              ? t.verifyingPayment
              : t.payButton(formatTHB(order.amountMinor))}
        </button>
      </form>
    </section>
  );
}
