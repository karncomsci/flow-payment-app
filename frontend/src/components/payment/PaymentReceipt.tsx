"use client";

import { formatTHB, type PaymentStatusResponse } from "@/types/payment";

interface PaymentReceiptProps {
  receipt: PaymentStatusResponse;
  itemName: string;
  onStartNewOrder: () => void;
  startingNew?: boolean;
}

function formatMaskedCard(brand: string | null, last4: string | null): string {
  if (!brand && !last4) {
    return "Card payment";
  }
  const label = brand ? brand.toUpperCase() : "CARD";
  if (!last4) {
    return `${label} card payment`;
  }
  return `${label} **** ${last4}`;
}

export function PaymentReceipt({
  receipt,
  itemName,
  onStartNewOrder,
  startingNew = false,
}: PaymentReceiptProps) {
  return (
    <section
      aria-label="Payment Receipt"
      data-testid="payment-receipt"
      className="rounded-2xl border border-success/40 bg-surface p-6 shadow-sm"
    >
      <div className="mb-5 flex items-center gap-3">
        <div className="flex h-10 w-10 items-center justify-center rounded-full bg-success-surface text-success">
          <span aria-hidden="true" className="text-lg font-bold">
            ✓
          </span>
        </div>
        <div>
          <h2 className="text-xl font-semibold text-foreground">
            Payment Confirmed
          </h2>
          <p className="text-sm text-muted">
            Verified and recorded by the server.
          </p>
        </div>
      </div>

      <dl className="divide-y divide-border rounded-xl border border-border bg-background text-sm">
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Status</dt>
          <dd className="font-semibold uppercase text-success">
            {receipt.status}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Transaction Reference</dt>
          <dd className="font-mono text-xs text-foreground">
            {receipt.transactionId}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Item</dt>
          <dd className="font-medium text-foreground">{itemName}</dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Amount Paid</dt>
          <dd className="font-semibold text-foreground">
            {formatTHB(receipt.amountMinor)}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Cardholder Name</dt>
          <dd className="font-medium text-foreground">
            {receipt.cardholderName}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Receipt Email</dt>
          <dd className="font-medium text-foreground">{receipt.email}</dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">Payment Method</dt>
          <dd className="font-medium text-foreground">
            {formatMaskedCard(receipt.cardBrand, receipt.cardLast4)}
          </dd>
        </div>
      </dl>

      <div className="mt-6 flex justify-end">
        <button
          type="button"
          disabled={startingNew}
          onClick={onStartNewOrder}
          className="rounded-xl bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 disabled:opacity-60"
        >
          {startingNew ? "Starting..." : "Start New Order"}
        </button>
      </div>
    </section>
  );
}
