"use client";

import { useLanguage } from "@/lib/i18n";

export function LanguageSwitcher() {
  const { locale, setLocale } = useLanguage();

  return (
    <div
      role="group"
      aria-label="Language switcher"
      className="no-print inline-flex items-center rounded-xl border border-border bg-surface-subtle p-0.5 text-xs font-semibold"
    >
      <button
        type="button"
        data-testid="lang-switch-en"
        aria-pressed={locale === "en"}
        onClick={() => setLocale("en")}
        className={`rounded-lg px-2.5 py-1 transition ${
          locale === "en"
            ? "bg-primary text-primary-foreground shadow-xs"
            : "text-muted hover:text-foreground"
        }`}
      >
        EN
      </button>
      <button
        type="button"
        data-testid="lang-switch-th"
        aria-pressed={locale === "th"}
        onClick={() => setLocale("th")}
        className={`rounded-lg px-2.5 py-1 transition ${
          locale === "th"
            ? "bg-primary text-primary-foreground shadow-xs"
            : "text-muted hover:text-foreground"
        }`}
      >
        ไทย
      </button>
    </div>
  );
}
