"use client";

import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { useLanguage } from "@/lib/i18n";

export function AppHeader() {
  const { t } = useLanguage();

  return (
    <header className="no-print sticky top-0 z-20 border-b border-border bg-surface/90 backdrop-blur">
      <div className="mx-auto flex w-full max-w-[1440px] items-center justify-between gap-4 px-4 py-3.5 sm:px-6 lg:px-10">
        <div className="flex items-center gap-3">
          <div
            aria-hidden="true"
            className="flex h-10 w-10 items-center justify-center rounded-xl bg-primary text-base font-extrabold text-primary-foreground shadow-sm shadow-primary/30"
          >
            F
          </div>
          <h1 className="text-lg font-bold tracking-tight text-foreground sm:text-xl">
            {t.appTitle}
          </h1>
        </div>
        <LanguageSwitcher />
      </div>
    </header>
  );
}
