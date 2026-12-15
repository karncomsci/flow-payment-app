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
    <div className="min-h-screen bg-background">
      {/* Top Navigation Bar */}
      <header className="sticky top-0 z-20 border-b border-border bg-surface/90 backdrop-blur">
        <div className="mx-auto flex w-full max-w-[1440px] items-center justify-between gap-4 px-4 py-3.5 sm:px-6 lg:px-10">
          <div className="flex items-center gap-3">
            <div
              aria-hidden="true"
              className="flex h-10 w-10 items-center justify-center rounded-xl bg-primary text-base font-extrabold text-primary-foreground shadow-sm shadow-primary/30"
            >
              F
            </div>
            <div>
              <h1 className="text-lg font-bold tracking-tight text-foreground sm:text-xl">
                Flow Card Checkout
              </h1>
              <p className="text-xs font-medium text-muted">
                Stripe Test Mode · THB Guest Checkout
              </p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <span className="hidden items-center gap-1.5 rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-primary sm:inline-flex">
              <span className="h-2 w-2 rounded-full bg-success" />
              Secure Session
            </span>
            <Link
              href="/admin"
              className="rounded-xl border border-border bg-surface px-4 py-2 text-xs font-semibold text-foreground transition hover:border-primary hover:bg-surface-subtle hover:text-primary"
            >
              Admin Console
            </Link>
          </div>
        </div>
      </header>

      {/* Main Full-Width Container */}
      <main className="mx-auto w-full max-w-[1440px] px-4 py-7 sm:px-6 lg:px-10">
        {pageError && (
          <div className="mb-6">
            <ErrorAlert message={pageError} />
          </div>
        )}

        {loading || !order ? (
          <div className="rounded-2xl border border-border bg-surface p-12 text-center text-sm font-medium text-muted shadow-sm">
            Loading checkout...
          </div>
        ) : receipt ? (
          <div className="mx-auto max-w-2xl">
            <PaymentReceipt
              receipt={receipt}
              itemName={order.itemName}
              onStartNewOrder={handleStartNewOrder}
              startingNew={startingNew}
            />
          </div>
        ) : (
          <div className="grid grid-cols-1 items-start gap-8 lg:grid-cols-12">
            <div className="lg:col-span-7">
              <CatalogSelector
                items={catalog}
                categories={categories}
                selectedSkuId={order.skuId}
                disabled={switchingSku || Boolean(order.activeTransactionId)}
                onSelect={handleSelectSku}
              />
            </div>
            <div className="lg:col-span-5">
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
    </div>
  );
}
