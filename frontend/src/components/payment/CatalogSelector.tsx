"use client";

import { useMemo, useState } from "react";
import { formatTHB, type CatalogSKU } from "@/types/payment";

interface CatalogSelectorProps {
  items: CatalogSKU[];
  categories: string[];
  selectedSkuId: string;
  disabled?: boolean;
  onSelect: (skuId: string) => void;
}

export function CatalogSelector({
  items,
  categories,
  selectedSkuId,
  disabled = false,
  onSelect,
}: CatalogSelectorProps) {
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
      className="rounded-2xl border border-border bg-surface p-5 shadow-sm"
    >
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-lg font-semibold text-foreground">
            1. Select an Item
          </h2>
          <p className="text-sm text-muted">
            Server-priced catalog ({items.length} items, ฿10.00–฿199.00 THB)
          </p>
        </div>
        <span className="rounded-full bg-surface-subtle px-3 py-1 text-xs font-medium text-muted">
          Showing {filtered.length} of {items.length}
        </span>
      </div>

      <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div className="sm:col-span-2">
          <label htmlFor="catalog-search" className="sr-only">
            Search catalog items
          </label>
          <input
            id="catalog-search"
            type="search"
            value={search}
            disabled={disabled}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search by item name or SKU..."
            className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
          />
        </div>
        <div>
          <label htmlFor="catalog-category" className="sr-only">
            Filter by category
          </label>
          <select
            id="catalog-category"
            value={category}
            disabled={disabled}
            onChange={(e) => setCategory(e.target.value)}
            className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
          >
            <option value="ALL">All Categories</option>
            {categories.map((cat) => (
              <option key={cat} value={cat}>
                {cat}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div
        role="radiogroup"
        aria-label="Catalog items"
        className="max-h-64 space-y-2 overflow-y-auto pr-1"
      >
        {filtered.length === 0 ? (
          <p className="rounded-xl border border-dashed border-border p-4 text-center text-sm text-muted">
            No catalog items match your search.
          </p>
        ) : (
          filtered.map((item) => {
            const isSelected = item.skuId === selectedSkuId;
            return (
              <button
                key={item.skuId}
                type="button"
                role="radio"
                aria-checked={isSelected}
                disabled={disabled}
                onClick={() => onSelect(item.skuId)}
                className={`flex w-full items-center justify-between gap-3 rounded-xl border px-4 py-3 text-left transition ${
                  isSelected
                    ? "border-primary bg-primary/10 ring-1 ring-primary"
                    : "border-border bg-background hover:border-primary/50"
                } disabled:cursor-not-allowed disabled:opacity-60`}
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-foreground">
                    {item.name}
                  </p>
                  <p className="truncate text-xs text-muted">
                    {item.category} · {item.skuId}
                  </p>
                </div>
                <span className="shrink-0 text-sm font-semibold text-foreground">
                  {formatTHB(item.amountMinor)}
                </span>
              </button>
            );
          })
        )}
      </div>
    </section>
  );
}
