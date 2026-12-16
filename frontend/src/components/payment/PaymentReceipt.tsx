"use client";

import { useState } from "react";
import {
  ApiClientError,
  sendReceiptEmail,
  type SendReceiptEmailResponse,
} from "@/lib/api-client";
import { useLanguage } from "@/lib/i18n";
import { formatTHB, type OrderItem, type PaymentStatusResponse } from "@/types/payment";

interface PaymentReceiptProps {
  receipt: PaymentStatusResponse;
  itemName: string;
  items?: OrderItem[];
  onStartNewOrder?: () => void;
  startingNew?: boolean;
  pdfDownloadHref?: string;
  allowEmailSend?: boolean;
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
  items,
  onStartNewOrder,
  startingNew = false,
  pdfDownloadHref,
  allowEmailSend = true,
}: PaymentReceiptProps) {
  const { t } = useLanguage();
  const [sendingEmail, setSendingEmail] = useState(false);
  const [emailResult, setEmailResult] = useState<SendReceiptEmailResponse | null>(null);
  const [emailError, setEmailError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const downloadUrl =
    pdfDownloadHref ||
    `/api/v1/payments/${encodeURIComponent(receipt.transactionId)}/receipt.pdf`;

  const handlePrint = () => {
    window.print();
  };

  const handleEmailReceipt = async () => {
    if (sendingEmail) return;
    setSendingEmail(true);
    setEmailError(null);
    try {
      const res = await sendReceiptEmail(receipt.transactionId);
      setEmailResult(res);
    } catch (err) {
      setEmailError(
        err instanceof ApiClientError
          ? err.message
          : "Unable to send receipt email right now."
      );
    } finally {
      setSendingEmail(false);
    }
  };

  const handleCopyLink = async () => {
    if (!emailResult?.pdfUrl) return;
    try {
      await navigator.clipboard.writeText(emailResult.pdfUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard API unavailable in restricted context
    }
  };

  return (
    <section
      aria-label="Payment Receipt"
      data-testid="payment-receipt"
      className="rounded-2xl border border-success/40 bg-surface p-6 shadow-sm print:border-border print:shadow-none"
    >
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-full bg-success-surface text-success">
            <span aria-hidden="true" className="text-lg font-bold">
              ✓
            </span>
          </div>
          <div>
            <h2 className="text-xl font-bold text-foreground">
              {t.paymentConfirmed}
            </h2>
            <p className="text-sm text-muted">
              {t.receiptVerifiedSubtitle}
            </p>
          </div>
        </div>
        <span className="rounded-full bg-success-surface px-3 py-1 text-xs font-bold uppercase text-success">
          {receipt.status}
        </span>
      </div>

      <dl className="divide-y divide-border rounded-xl border border-border bg-background text-sm">
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.statusLabel}</dt>
          <dd className="font-semibold uppercase text-success">
            {receipt.status}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.txRefLabel}</dt>
          <dd className="font-mono text-xs text-foreground">
            {receipt.transactionId}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.itemLabel}</dt>
          {!items || items.length === 0 ? (
            <dd className="font-medium text-foreground">{itemName}</dd>
          ) : null}
        </div>
        {items && items.length > 0 && (
          <div className="px-4 py-3">
            <ul className="space-y-1.5" data-testid="receipt-items">
              {items.map((item) => (
                <li
                  key={item.skuId}
                  className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5"
                >
                  <span className="font-medium text-foreground">
                    {item.name}{" "}
                    <span className="font-normal text-muted">×{item.quantity}</span>
                  </span>
                  <span className="font-semibold tabular-nums text-foreground">
                    {formatTHB(item.lineAmountMinor)}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.amountPaidLabel}</dt>
          <dd className="font-bold text-primary">
            {formatTHB(receipt.amountMinor)}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.cardholderNameLabel}</dt>
          <dd className="font-medium text-foreground">
            {receipt.cardholderName}
          </dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.receiptEmailLabel}</dt>
          <dd className="font-medium text-foreground">{receipt.email}</dd>
        </div>
        <div className="flex flex-wrap justify-between gap-2 px-4 py-3">
          <dt className="text-muted">{t.paymentMethodLabel}</dt>
          <dd className="font-medium text-foreground">
            {formatMaskedCard(receipt.cardBrand, receipt.cardLast4)}
          </dd>
        </div>
      </dl>

      {emailError && (
        <div
          role="alert"
          className="no-print mt-4 rounded-xl border border-danger/40 bg-danger-surface px-4 py-3 text-xs font-medium text-danger"
        >
          {emailError}
        </div>
      )}

      {emailResult && (
        <div
          role="status"
          data-testid="receipt-email-status"
          className="no-print mt-4 space-y-2 rounded-xl border border-primary/30 bg-surface-subtle p-4 text-xs text-foreground"
        >
          <p className="font-semibold text-primary">
            {emailResult.deliveryMode === "preview"
              ? t.signedLinkReady(emailResult.recipient)
              : t.receiptEmailSent(emailResult.recipient)}
          </p>
          <p className="text-muted">
            {emailResult.deliveryMode === "preview"
              ? t.previewEmailHint
              : t.sentEmailHint}
          </p>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <a
              href={emailResult.pdfUrl}
              download
              data-testid="signed-pdf-link"
              className="rounded-lg bg-primary px-3 py-1.5 font-semibold text-primary-foreground transition hover:bg-primary-hover"
            >
              {t.openSignedPdfLink}
            </a>
            <a
              href={emailResult.receiptUrl}
              target="_blank"
              rel="noopener noreferrer"
              data-testid="signed-receipt-page-link"
              className="rounded-lg border border-border bg-surface px-3 py-1.5 font-semibold text-foreground transition hover:border-primary hover:text-primary"
            >
              {t.viewPrintableReceiptPage}
            </a>
            <button
              type="button"
              onClick={handleCopyLink}
              className="rounded-lg border border-border bg-surface px-3 py-1.5 font-medium text-muted transition hover:text-foreground"
            >
              {copied ? t.copied : t.copyPdfLink}
            </button>
          </div>
        </div>
      )}

      <div className="no-print mt-6 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <a
            href={downloadUrl}
            download
            data-testid="download-pdf-btn"
            className="inline-flex items-center rounded-xl border border-primary bg-surface-subtle px-4 py-2.5 text-sm font-semibold text-primary transition hover:bg-primary hover:text-primary-foreground"
          >
            {t.downloadPdf}
          </a>
          <button
            type="button"
            onClick={handlePrint}
            data-testid="print-pdf-btn"
            className="inline-flex items-center rounded-xl border border-border bg-surface px-4 py-2.5 text-sm font-semibold text-foreground transition hover:border-primary hover:text-primary"
          >
            {t.printSavePdf}
          </button>
          {allowEmailSend && (
            <button
              type="button"
              disabled={sendingEmail}
              onClick={handleEmailReceipt}
              data-testid="email-receipt-btn"
              className="inline-flex items-center rounded-xl border border-border bg-surface px-4 py-2.5 text-sm font-semibold text-foreground transition hover:border-primary hover:text-primary disabled:opacity-60"
            >
              {sendingEmail ? t.sending : t.emailReceipt}
            </button>
          )}
        </div>

        {onStartNewOrder && (
          <button
            type="button"
            disabled={startingNew}
            onClick={onStartNewOrder}
            className="rounded-xl bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 disabled:opacity-60"
          >
            {startingNew ? t.starting : t.startNewOrder}
          </button>
        )}
      </div>
    </section>
  );
}
