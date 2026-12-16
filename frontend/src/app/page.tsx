"use client";

import { useEffect, useMemo, useRef, useState, type MouseEvent } from "react";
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
  MAX_ITEM_QUANTITY,
  type CatalogSKU,
  type CheckoutSessionResponse,
  type OrderItem,
} from "@/types/payment";

function itemsToQuantities(items: OrderItem[]): Record<string, number> {
  const quantities: Record<string, number> = {};
  for (const item of items) {
    if (item.quantity > 0) {
      quantities[item.skuId] = item.quantity;
    }
  }
  return quantities;
}

export default function CatalogPage() {
  const { t } = useLanguage();
  const [catalog, setCatalog] = useState<CatalogSKU[]>([]);
  const [categories, setCategories] = useState<string[]>([]);
  const [order, setOrder] = useState<CheckoutSessionResponse | null>(null);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [pageError, setPageError] = useState<string | null>(null);

  const quantitiesRef = useRef<Record<string, number>>({});
  const pendingSyncRef = useRef(0);
  const syncFailedRef = useRef(false);
  const syncChainRef = useRef<Promise<void>>(Promise.resolve());

  useEffect(() => {
    let active = true;
    const init = async () => {
      try {
        const [catRes, sessRes] = await Promise.all([
          fetchCatalogSKUs({ limit: 150 }),
          bootstrapCheckoutSession(),
        ]);
        if (!active) return;
        const initial = itemsToQuantities(sessRes.items);
        quantitiesRef.current = initial;
        setCatalog(catRes.items);
        setCategories(catRes.categories);
        setQuantities(initial);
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

  const selectedItems = useMemo(
    () =>
      catalog
        .filter((item) => (quantities[item.skuId] ?? 0) > 0)
        .map((item) => {
          const quantity = quantities[item.skuId];
          return { ...item, quantity, lineAmountMinor: item.amountMinor * quantity };
        }),
    [catalog, quantities]
  );

  const totalMinor = useMemo(
    () => selectedItems.reduce((sum, item) => sum + item.lineAmountMinor, 0),
    [selectedItems]
  );

  const canContinue = !syncing && selectedItems.length > 0;

  const resyncFromServer = async () => {
    try {
      const current = await bootstrapCheckoutSession();
      const restored = itemsToQuantities(current.items);
      quantitiesRef.current = restored;
      setQuantities(restored);
      setOrder(current);
    } catch {
      // Keep the optimistic state and let the next interaction retry.
    }
  };

  const handleChangeQuantity = (skuId: string, nextQuantity: number) => {
    if (!order || order.activeTransactionId) return;
    const clamped = Math.max(0, Math.min(MAX_ITEM_QUANTITY, Math.floor(nextQuantity)));
    const next = { ...quantitiesRef.current };
    if (clamped <= 0) {
      delete next[skuId];
    } else {
      next[skuId] = clamped;
    }
    quantitiesRef.current = next;
    setQuantities(next);
    setPageError(null);

    const items = catalog
      .filter((item) => (next[item.skuId] ?? 0) > 0)
      .map((item) => ({ skuId: item.skuId, quantity: next[item.skuId] }));
    if (items.length === 0) {
      // An empty cart is only a local draft; the server requires at least one item.
      return;
    }

    pendingSyncRef.current += 1;
    setSyncing(true);
    syncChainRef.current = syncChainRef.current.then(async () => {
      try {
        const updated = await bootstrapCheckoutSession({ items });
        setOrder(updated);
      } catch (err) {
        syncFailedRef.current = true;
        setPageError(
          err instanceof ApiClientError
            ? err.message
            : "Unable to update the selected items."
        );
      } finally {
        pendingSyncRef.current -= 1;
        if (pendingSyncRef.current === 0) {
          setSyncing(false);
          if (syncFailedRef.current) {
            syncFailedRef.current = false;
            void resyncFromServer();
          }
        }
      }
    });
  };

  const handleContinue = (e: MouseEvent<HTMLAnchorElement>) => {
    if (!canContinue) {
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
              quantities={quantities}
              disabled={Boolean(order.activeTransactionId)}
              onChangeQuantity={handleChangeQuantity}
            />

            <div className="mt-6 rounded-2xl border border-border bg-surface p-5 shadow-sm">
              <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
                <div className="min-w-0 flex-1">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-muted">
                    {t.selectedItemLabel}
                  </p>
                  {selectedItems.length === 0 ? (
                    <p
                      data-testid="empty-cart-hint"
                      className="mt-1 text-sm text-muted"
                    >
                      {t.noItemsSelected}
                    </p>
                  ) : (
                    <ul
                      data-testid="selected-items-summary"
                      className="mt-2 space-y-1.5"
                    >
                      {selectedItems.map((item) => (
                        <li
                          key={item.skuId}
                          className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 text-sm"
                        >
                          <span className="min-w-0 truncate font-semibold text-foreground">
                            {item.name}{" "}
                            <span className="font-normal text-muted">×{item.quantity}</span>
                          </span>
                          <span className="font-semibold tabular-nums text-foreground">
                            {formatTHB(item.lineAmountMinor)}
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
                <div className="flex flex-wrap items-center gap-4">
                  <div className="text-right">
                    <p className="text-[11px] font-semibold uppercase tracking-wider text-muted">
                      {t.totalDue}
                    </p>
                    <p
                      data-testid="catalog-total"
                      className="text-xl font-extrabold tracking-tight text-primary"
                    >
                      {formatTHB(totalMinor)}
                    </p>
                  </div>
                  <Link
                    href="/pay"
                    data-testid="continue-to-payment"
                    aria-disabled={!canContinue}
                    onClick={handleContinue}
                    className={`inline-flex h-12 items-center justify-center rounded-xl bg-primary px-6 text-sm font-bold text-primary-foreground shadow-lg shadow-primary/25 transition hover:bg-primary-hover focus:outline-none focus:ring-2 focus:ring-primary/40 active:scale-[0.99] ${
                      canContinue ? "" : "pointer-events-none opacity-60"
                    }`}
                  >
                    {t.continueToPayment}
                  </Link>
                </div>
              </div>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
