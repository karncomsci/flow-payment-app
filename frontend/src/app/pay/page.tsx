"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { AppHeader } from "@/components/AppHeader";
import { CheckoutForm } from "@/components/payment/CheckoutForm";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import { PaymentProvider } from "@/components/payment/PaymentProvider";
import { PaymentReceipt } from "@/components/payment/PaymentReceipt";
import { ApiClientError, bootstrapCheckoutSession } from "@/lib/api-client";
import { useLanguage } from "@/lib/i18n";
import type {
  CheckoutSessionResponse,
  PaymentStatusResponse,
} from "@/types/payment";

export default function PaymentPage() {
  const { t } = useLanguage();
  const router = useRouter();
  const [order, setOrder] = useState<CheckoutSessionResponse | null>(null);
  const [receipt, setReceipt] = useState<PaymentStatusResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [startingNew, setStartingNew] = useState(false);
  const [pageError, setPageError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    const init = async () => {
      try {
        const sessRes = await bootstrapCheckoutSession();
        if (!active) return;
        setOrder(sessRes);
      } catch (err) {
        if (!active) return;
        setPageError(
          err instanceof ApiClientError
            ? err.message
            : "Unable to load checkout session. Please refresh."
        );
      } finally {
        if (active) setLoading(false);
      }
    };
    void init();
    return () => {
      active = false;
    };
  }, []);

  const handleStartNewOrder = async () => {
    setStartingNew(true);
    setPageError(null);
    try {
      await bootstrapCheckoutSession({ startNew: true });
      router.push("/");
    } catch (err) {
      setPageError(
        err instanceof ApiClientError
          ? err.message
          : "Unable to start a new order."
      );
    } finally {
      setStartingNew(false);
    }
  };

  const handlePaymentConfirmed = useCallback(
    (confirmed: PaymentStatusResponse) => {
      setReceipt(confirmed);
    },
    []
  );

  return (
    <div className="min-h-screen bg-background">
      <AppHeader />

      <main className="mx-auto w-full max-w-[1440px] px-4 py-7 sm:px-6 lg:px-10">
        <div className="mx-auto w-full max-w-3xl">
          <Link
            href="/"
            className="mb-4 inline-flex items-center gap-1.5 text-sm font-semibold text-primary transition hover:text-primary-hover"
          >
            <span aria-hidden="true">←</span>
            {t.backToProducts}
          </Link>

          {pageError && (
            <div className="mb-6">
              <ErrorAlert message={pageError} />
            </div>
          )}

          {loading || !order ? (
            <div className="rounded-2xl border border-border bg-surface p-12 text-center text-sm font-medium text-muted shadow-sm">
              {t.loadingCheckout}
            </div>
          ) : receipt ? (
            <PaymentReceipt
              receipt={receipt}
              itemName={order.itemName}
              items={order.items}
              onStartNewOrder={handleStartNewOrder}
              startingNew={startingNew}
            />
          ) : (
            <PaymentProvider>
              {(adapter) => (
                <CheckoutForm
                  adapter={adapter}
                  order={order}
                  initialTransactionId={order.activeTransactionId}
                  onPaymentConfirmed={handlePaymentConfirmed}
                />
              )}
            </PaymentProvider>
          )}
        </div>
      </main>
    </div>
  );
}
