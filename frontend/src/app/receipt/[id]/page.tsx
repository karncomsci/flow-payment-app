"use client";

import { useEffect, useState } from "react";
import { useParams, useSearchParams } from "next/navigation";
import Link from "next/link";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import { PaymentReceipt } from "@/components/payment/PaymentReceipt";
import {
  ApiClientError,
  fetchSignedReceipt,
  type SignedReceiptResponse,
} from "@/lib/api-client";

export default function ReceiptDetailPage() {
  const params = useParams<{ id: string }>();
  const searchParams = useSearchParams();
  const paymentId = params?.id || "";
  const token = searchParams.get("token") || undefined;

  const [data, setData] = useState<SignedReceiptResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!paymentId) return;
    let active = true;
    const load = async () => {
      try {
        const res = await fetchSignedReceipt(paymentId, token);
        if (active) setData(res);
      } catch (err) {
        if (!active) return;
        setError(
          err instanceof ApiClientError
            ? err.message
            : "This receipt link is invalid or has expired."
        );
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [paymentId, token]);

  return (
    <div className="min-h-screen bg-background">
      <header className="no-print border-b border-border bg-surface">
        <div className="mx-auto flex max-w-3xl items-center justify-between px-4 py-4 sm:px-6">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-primary text-sm font-extrabold text-primary-foreground">
              F
            </div>
            <span className="text-base font-bold text-foreground">
              Flow Payment Receipt
            </span>
          </div>
          <Link
            href="/"
            className="rounded-xl border border-border bg-surface px-3.5 py-1.5 text-xs font-semibold text-foreground transition hover:border-primary hover:text-primary"
          >
            Back to Checkout
          </Link>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-8 sm:px-6">
        {loading ? (
          <div className="rounded-2xl border border-border bg-surface p-10 text-center text-sm text-muted">
            Loading official receipt...
          </div>
        ) : error || !data ? (
          <ErrorAlert message={error || "Receipt unavailable."} />
        ) : (
          <PaymentReceipt
            receipt={{
              transactionId: data.transactionId,
              orderId: data.orderId,
              status: data.status,
              amountMinor: data.amountMinor,
              currency: data.currency,
              cardholderName: data.cardholderName,
              email: data.email,
              cardBrand: data.cardBrand,
              cardLast4: data.cardLast4,
              failureMessage: null,
              updatedAt: data.updatedAt,
            }}
            itemName={data.itemName}
            pdfDownloadHref={data.pdfDownloadPath}
            allowEmailSend={false}
          />
        )}
      </main>
    </div>
  );
}
