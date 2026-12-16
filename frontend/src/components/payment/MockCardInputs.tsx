"use client";

import { useRef, useState, type ReactNode } from "react";
import { useLanguage } from "@/lib/i18n";
import type {
  CardFieldsState,
  ConfirmPaymentParams,
  ConfirmPaymentResult,
  PaymentAdapterContextValue,
} from "@/components/payment/StripeElementsProvider";

interface MockCardProviderProps {
  children: (adapter: PaymentAdapterContextValue) => ReactNode;
}

/**
 * TEST-ONLY mock card adapter for Playwright `checkout-mock` profile.
 * Tree-shaken from production builds via literal NEXT_PUBLIC_E2E_MOCK_STRIPE === "true" guard.
 * Uses uncontrolled refs so even in E2E mock mode, raw PAN/CVV never live in React state or leave the browser.
 */
export function MockCardProvider({ children }: MockCardProviderProps) {
  const { t } = useLanguage();
  const numberRef = useRef<HTMLInputElement>(null);
  const expiryRef = useRef<HTMLInputElement>(null);
  const cvcRef = useRef<HTMLInputElement>(null);

  const [cardState, setCardState] = useState<CardFieldsState>({
    numberComplete: false,
    expiryComplete: false,
    cvcComplete: false,
    numberError: null,
    expiryError: null,
    cvcError: null,
  });

  const validateMockCard = () => {
    const rawNum = (numberRef.current?.value || "").replace(/\s+/g, "");
    const rawExp = (expiryRef.current?.value || "").trim();
    const rawCvc = (cvcRef.current?.value || "").trim();

    const numValid = /^\d{15,19}$/.test(rawNum);
    const expValid = /^(0[1-9]|1[0-2])\/\d{2}$/.test(rawExp);
    const cvcValid = /^\d{3,4}$/.test(rawCvc);

    setCardState({
      numberComplete: numValid,
      expiryComplete: expValid,
      cvcComplete: cvcValid,
      numberError: rawNum && !numValid ? "Please enter a valid card number." : null,
      expiryError: rawExp && !expValid ? "Use MM/YY format." : null,
      cvcError: rawCvc && !cvcValid ? "Enter a 3 or 4 digit CVV." : null,
    });
  };

  const adapter: PaymentAdapterContextValue = {
    isMock: true,
    ready: true,
    cardState,
    async confirmCardPayment(_params: ConfirmPaymentParams): Promise<ConfirmPaymentResult> {
      const rawNum = (numberRef.current?.value || "").replace(/\s+/g, "");
      if (rawNum === "4000000000000002") {
        return {
          errorMessage:
            "Your card was declined. Please check your card details or try another card.",
        };
      }
      // Never send raw PAN/CVV anywhere — mock confirmation simply yields to server webhook polling.
      return {};
    },
    async handleCardAction(): Promise<ConfirmPaymentResult> {
      return {};
    },
    renderCardFields(disabled: boolean) {
      return (
        <div className="space-y-4" data-testid="mock-card-inputs">
          <div>
            <label
              htmlFor="mock-card-number"
              className="mb-1.5 block text-sm font-medium text-foreground"
            >
              {t.cardNumberLabel}
            </label>
            <input
              id="mock-card-number"
              ref={numberRef}
              type="text"
              inputMode="numeric"
              autoComplete="off"
              disabled={disabled}
              placeholder="4242 4242 4242 4242"
              onChange={validateMockCard}
              onBlur={validateMockCard}
              className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
            />
            {cardState.numberError && (
              <p role="alert" className="mt-1 text-xs text-danger">
                {cardState.numberError}
              </p>
            )}
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label
                htmlFor="mock-card-expiry"
                className="mb-1.5 block text-sm font-medium text-foreground"
              >
                {t.expiryLabel}
              </label>
              <input
                id="mock-card-expiry"
                ref={expiryRef}
                type="text"
                inputMode="numeric"
                autoComplete="off"
                disabled={disabled}
                placeholder="12/30"
                onChange={validateMockCard}
                onBlur={validateMockCard}
                className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
              />
              {cardState.expiryError && (
                <p role="alert" className="mt-1 text-xs text-danger">
                  {cardState.expiryError}
                </p>
              )}
            </div>

            <div>
              <label
                htmlFor="mock-card-cvc"
                className="mb-1.5 block text-sm font-medium text-foreground"
              >
                {t.cvvLabel}
              </label>
              <input
                id="mock-card-cvc"
                ref={cvcRef}
                type="password"
                inputMode="numeric"
                autoComplete="off"
                disabled={disabled}
                placeholder="123"
                onChange={validateMockCard}
                onBlur={validateMockCard}
                className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-60"
              />
              {cardState.cvcError && (
                <p role="alert" className="mt-1 text-xs text-danger">
                  {cardState.cvcError}
                </p>
              )}
            </div>
          </div>
        </div>
      );
    },
  };

  return <>{children(adapter)}</>;
}
