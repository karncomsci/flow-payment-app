"use client";

import { useEffect, useState, type MouseEvent } from "react";
import Link from "next/link";
import { AppHeader } from "@/components/AppHeader";
import { CatalogSelector } from "@/components/payment/CatalogSelector";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import {
  ApiClientError,
  bootstrapCheckoutSession,
  fetchCatalogSKUs,
} from "@/lib/api-client";
import { useLanguage } from "@/lib/i18n";
import {
  formatTHB,
  type CatalogSKU,
  type CheckoutSessionResponse,
} from "@/types/payment";

export default function CatalogPage() {
  const { t } = useLanguage();
  const [catalog, setCatalog] = useState<CatalogSKU[]>([]);
  const [categories, setCategories] = useState<string[]>([]);
  const [order, setOrder] = useState<CheckoutSessionResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [switchingSku, setSwitchingSku] = useState(false);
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

  const handleContinue = (e: MouseEvent<HTMLAnchorElement>) => {
    if (!order || switchingSku) {
      e.preventDefault();
    }
  };

  return (
    <div className="min-h-screen bg-background">
      <AppHeader />

      <main className="mx-auto w-full max-w-5xl px-4 py-7 sm:px-6 lg:px-10">
        {pageError && (
          <div className="mb-6">
            <ErrorAlert message={pageError} />
          </div>
        )}

        {loading || !order ? (
          <div className="rounded-2xl border border-border bg-surface p-12 text-center text-sm font-medium text-muted shadow-sm">
            {t.loadingCheckout}
          </div>
        ) : (
          <>
            <CatalogSelector
              items={catalog}
              categories={categories}
              selectedSkuId={order.skuId}
              disabled={switchingSku || Boolean(order.activeTransactionId)}
              onSelect={handleSelectSku}
            />

            <div className="mt-6 flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-border bg-surface p-5 shadow-sm">
              <div className="min-w-0">
                <p className="text-[11px] font-semibold uppercase tracking-wider text-muted">
                  {t.selectedItemLabel}
                </p>
                <p className="truncate text-base font-semibold text-foreground">
                  {order.itemName}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-4">
                <div className="text-right">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-muted">
                    {t.totalDue}
                  </p>
                  <p className="text-xl font-extrabold tracking-tight text-primary">
                    {formatTHB(order.amountMinor)}
                  </p>
                </div>
                <Link
                  href="/pay"
                  data-testid="continue-to-payment"
                  aria-disabled={switchingSku}
                  onClick={handleContinue}
                  className={`inline-flex h-12 items-center justify-center rounded-xl bg-primary px-6 text-sm font-bold text-primary-foreground shadow-lg shadow-primary/25 transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 active:scale-[0.99] ${
                    switchingSku ? "pointer-events-none opacity-60" : ""
                  }`}
                >
                  {t.continueToPayment}
                </Link>
              </div>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
