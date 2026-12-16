"use client";

import { useMemo, useState } from "react";
import { useLanguage } from "@/lib/i18n";
import {
  formatTHB,
  MAX_ITEM_QUANTITY,
  type CatalogSKU,
} from "@/types/payment";

interface CatalogSelectorProps {
  items: CatalogSKU[];
  categories: string[];
  quantities: Record<string, number>;
  disabled?: boolean;
  onChangeQuantity: (skuId: string, quantity: number) => void;
}

export function CatalogSelector({
  items,
  categories,
  quantities,
  disabled = false,
  onChangeQuantity,
}: CatalogSelectorProps) {
  const { t } = useLanguage();
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("ALL");

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return items.filter((item) => {
      if (category !== "ALL" && item.category !== category) {
        return false;
      }
      if (!q) return true;
      return (
        item.name.toLowerCase().includes(q) ||
        item.description.toLowerCase().includes(q) ||
        item.skuId.toLowerCase().includes(q)
      );
    });
  }, [items, search, category]);

  return (
    <section
      aria-label="Sample Product Catalog"
      className="rounded-2xl border border-border bg-surface p-6 shadow-sm"
    >
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div>
          <span className="inline-flex items-center rounded-full bg-surface-subtle px-2.5 py-0.5 text-xs font-semibold text-primary">
            {t.step1Badge}
          </span>
          <h2 className="mt-1.5 text-xl font-bold tracking-tight text-foreground">
            {t.chooseProduct}
          </h2>
          <p className="text-sm text-muted">
            {t.catalogSubtitle(items.length)}
          </p>
        </div>
        <span className="rounded-full border border-border bg-surface-subtle px-3.5 py-1 text-xs font-semibold text-primary">
          {t.showingCount(filtered.length, items.length)}
        </span>
      </div>

      <div className="mb-5 grid grid-cols-1 gap-3 sm:grid-cols-12">
        <div className="sm:col-span-8">
          <label htmlFor="catalog-search" className="sr-only">
            {t.searchCatalogLabel}
          </label>
          <input
            id="catalog-search"
            type="search"
            value={search}
            disabled={disabled}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t.searchCatalogPlaceholder}
            className="h-11 w-full rounded-xl border border-border bg-background px-4 text-sm text-foreground placeholder:text-muted transition focus:border-primary focus:bg-surface focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-60"
          />
        </div>
        <div className="sm:col-span-4">
          <label htmlFor="catalog-category" className="sr-only">
            {t.filterCategoryLabel}
          </label>
          <select
            id="catalog-category"
            value={category}
            disabled={disabled}
            onChange={(e) => setCategory(e.target.value)}
            className="h-11 w-full rounded-xl border border-border bg-background px-3.5 text-sm font-medium text-foreground transition focus:border-primary focus:bg-surface focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-60"
          >
            <option value="ALL">{t.allCategories}</option>
            {categories.map((cat) => (
              <option key={cat} value={cat}>
                {cat}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div
        role="group"
        aria-label="Catalog items"
        className="grid max-h-[540px] grid-cols-1 gap-3 overflow-y-auto pr-1 sm:grid-cols-2"
      >
        {filtered.length === 0 ? (
          <p className="col-span-full rounded-xl border border-dashed border-border bg-background p-8 text-center text-sm text-muted">
            {t.noCatalogMatch}
          </p>
        ) : (
          filtered.map((item) => {
            const quantity = quantities[item.skuId] ?? 0;
            const isSelected = quantity > 0;
            return (
              <div
                key={item.skuId}
                className={`rounded-xl border p-4 transition-all ${
                  isSelected
                    ? "border-primary bg-surface-subtle shadow-sm ring-2 ring-primary/20"
                    : "border-border bg-surface hover:border-primary/50 hover:bg-surface-subtle/50"
                } ${disabled ? "opacity-60" : ""}`}
              >
                <button
                  type="button"
                  role="checkbox"
                  aria-checked={isSelected}
                  disabled={disabled}
                  onClick={() => onChangeQuantity(item.skuId, isSelected ? 0 : 1)}
                  className="flex w-full flex-col text-left disabled:cursor-not-allowed"
                >
                  <span className="flex w-full items-start justify-between gap-2">
                    <span className="inline-flex rounded-md bg-background px-2 py-0.5 text-[11px] font-medium text-muted">
                      {item.category}
                    </span>
                    <span
                      className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-md border text-[10px] font-bold transition ${
                        isSelected
                          ? "border-primary bg-primary text-primary-foreground"
                          : "border-border bg-surface text-transparent"
                      }`}
                      aria-hidden="true"
                    >
                      ✓
                    </span>
                  </span>

                  <span className="mt-2.5 block min-w-0">
                    <span className="block truncate text-sm font-semibold text-foreground">
                      {item.name}
                    </span>
                    <span className="mt-0.5 block truncate font-mono text-[11px] text-muted">
                      {item.skuId}
                    </span>
                  </span>

                  <span className="mt-3 flex w-full items-baseline justify-between border-t border-border/70 pt-2.5">
                    <span className="text-[11px] text-muted">{t.serverPrice}</span>
                    <span className="text-sm font-bold text-primary">
                      {formatTHB(item.amountMinor)}
                    </span>
                  </span>
                </button>

                {isSelected && (
                  <div className="mt-3 flex items-center justify-between gap-2 border-t border-border/70 pt-3">
                    <span className="text-xs font-medium text-muted">
                      {t.quantityLabel}
                    </span>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        aria-label={`${t.decreaseQuantity}: ${item.name}`}
                        data-testid={`decrease-qty-${item.skuId}`}
                        disabled={disabled}
                        onClick={() => onChangeQuantity(item.skuId, quantity - 1)}
                        className="flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-surface text-base font-bold text-foreground transition hover:border-primary hover:text-primary disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        −
                      </button>
                      <span
                        data-testid={`quantity-${item.skuId}`}
                        aria-live="polite"
                        className="min-w-7 text-center text-sm font-bold tabular-nums text-foreground"
                      >
                        {quantity}
                      </span>
                      <button
                        type="button"
                        aria-label={`${t.increaseQuantity}: ${item.name}`}
                        data-testid={`increase-qty-${item.skuId}`}
                        disabled={disabled || quantity >= MAX_ITEM_QUANTITY}
                        onClick={() => onChangeQuantity(item.skuId, quantity + 1)}
                        className="flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-surface text-base font-bold text-foreground transition hover:border-primary hover:text-primary disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        +
                      </button>
                    </div>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </section>
  );
}
