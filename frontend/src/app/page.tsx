"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { CatalogSelector } from "@/components/payment/CatalogSelector";
import { CheckoutForm } from "@/components/payment/CheckoutForm";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import { PaymentProvider } from "@/components/payment/PaymentProvider";
import { PaymentReceipt } from "@/components/payment/PaymentReceipt";
import {
  ApiClientError,
  bootstrapCheckoutSession,
  fetchCatalogSKUs,
} from "@/lib/api-client";
import type {
  CatalogSKU,
  CheckoutSessionResponse,
  PaymentStatusResponse,
} from "@/types/payment";

export default function CheckoutPage() {
  const [catalog, setCatalog] = useState<CatalogSKU[]>([]);
  const [categories, setCategories] = useState<string[]>([]);
  const [order, setOrder] = useState<CheckoutSessionResponse | null>(null);
  const [receipt, setReceipt] = useState<PaymentStatusResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [switchingSku, setSwitchingSku] = useState(false);
  const [startingNew, setStartingNew] = useState(false);
  const [pageError, setPageError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    const init = async () => {
      try {
        const [catRes, sessRes] = await Promise.all([
          fetchCatalogSKUs({ limit: 150 }),
          bootstrapCheckoutSession(),
        ]);
        if (!active) return;
        setCatalog(catRes.items);
        setCategories(catRes.categories);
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

  const handleSelectSku = async (skuId: string) => {
    if (!order || skuId === order.skuId || switchingSku) return;
    setSwitchingSku(true);
    setPageError(null);
    try {
      const updated = await bootstrapCheckoutSession({ skuId });
      setOrder(updated);
    } catch (err) {
      setPageError(
        err instanceof ApiClientError
          ? err.message
          : "Unable to switch item on this order."
      );
    } finally {
      setSwitchingSku(false);
    }
  };

  const handleStartNewOrder = async () => {
    setStartingNew(true);
    setPageError(null);
    try {
      const fresh = await bootstrapCheckoutSession({ startNew: true });
      setReceipt(null);
      setOrder(fresh);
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

  const handlePaymentConfirmed = useCallback((confirmed: PaymentStatusResponse) => {
    setReceipt(confirmed);
  }, []);

  return (
    <main className="mx-auto max-w-4xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-8 flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary">
            Stripe Test Mode · THB Guest Checkout
          </p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
            Flow Card Checkout
          </h1>
        </div>
        <Link
          href="/admin"
          className="rounded-xl border border-border bg-surface px-3.5 py-2 text-xs font-medium text-muted transition hover:border-primary hover:text-foreground"
        >
          Admin Console
        </Link>
      </header>

      {pageError && (
        <div className="mb-6">
          <ErrorAlert message={pageError} />
        </div>
      )}

      {loading || !order ? (
        <div className="rounded-2xl border border-border bg-surface p-8 text-center text-sm text-muted">
          Loading checkout...
        </div>
      ) : receipt ? (
        <PaymentReceipt
          receipt={receipt}
          itemName={order.itemName}
          onStartNewOrder={handleStartNewOrder}
          startingNew={startingNew}
        />
      ) : (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <div className="lg:col-span-5">
            <CatalogSelector
              items={catalog}
              categories={categories}
              selectedSkuId={order.skuId}
              disabled={switchingSku || Boolean(order.activeTransactionId)}
              onSelect={handleSelectSku}
            />
          </div>
          <div className="lg:col-span-7">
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
          </div>
        </div>
      )}
    </main>
  );
}
