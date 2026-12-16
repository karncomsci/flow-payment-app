"use client";

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { loadStripe } from "@stripe/stripe-js/pure";
import type { Stripe, StripeElementStyle } from "@stripe/stripe-js";
import {
  CardCvcElement,
  CardExpiryElement,
  CardNumberElement,
  Elements,
  useElements,
  useStripe,
} from "@stripe/react-stripe-js";
import { useLanguage } from "@/lib/i18n";

export interface CardFieldsState {
  numberComplete: boolean;
  expiryComplete: boolean;
  cvcComplete: boolean;
  numberError: string | null;
  expiryError: string | null;
  cvcError: string | null;
}

export interface ConfirmPaymentParams {
  clientSecret: string;
  cardholderName: string;
  email: string;
}

export interface ConfirmPaymentResult {
  errorMessage?: string;
  requiresAction?: boolean;
}

export interface PaymentAdapterContextValue {
  isMock: boolean;
  ready: boolean;
  cardState: CardFieldsState;
  confirmCardPayment: (params: ConfirmPaymentParams) => Promise<ConfirmPaymentResult>;
  handleCardAction: (clientSecret: string) => Promise<ConfirmPaymentResult>;
  renderCardFields: (disabled: boolean) => ReactNode;
}

let stripePromiseSingleton: Promise<Stripe | null> | null = null;

function getStripePromise(): Promise<Stripe | null> {
  if (!stripePromiseSingleton) {
    const key = process.env.NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY || "";
    stripePromiseSingleton = key ? loadStripe(key) : Promise.resolve(null);
  }
  return stripePromiseSingleton;
}

function usePrefersDark(): boolean {
  const [dark, setDark] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    setDark(mq.matches);
    const handler = (e: MediaQueryListEvent) => setDark(e.matches);
    mq.addEventListener("change", handler);
    return () => mq.removeEventListener("change", handler);
  }, []);
  return dark;
}

interface InnerProps {
  children: (adapter: PaymentAdapterContextValue) => ReactNode;
}

function StripeElementsInner({ children }: InnerProps) {
  const { t } = useLanguage();
  const stripe = useStripe();
  const elements = useElements();
  const isDark = usePrefersDark();

  const [cardState, setCardState] = useState<CardFieldsState>({
    numberComplete: false,
    expiryComplete: false,
    cvcComplete: false,
    numberError: null,
    expiryError: null,
    cvcError: null,
  });

  const elementStyle = useMemo<StripeElementStyle>(
    () => ({
      base: {
        color: isDark ? "#f8fafc" : "#0b192c",
        fontSize: "15px",
        fontFamily:
          '"Inter", ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif',
        "::placeholder": {
          color: isDark ? "#94a3b8" : "#64748b",
        },
        iconColor: isDark ? "#3b82f6" : "#0f52ff",
      },
      invalid: {
        color: isDark ? "#f87171" : "#dc2626",
        iconColor: isDark ? "#f87171" : "#dc2626",
      },
    }),
    [isDark]
  );

  const adapter: PaymentAdapterContextValue = {
    isMock: false,
    ready: Boolean(stripe && elements),
    cardState,
    async confirmCardPayment({ clientSecret, cardholderName, email }) {
      if (!stripe || !elements) {
        return { errorMessage: "Secure card form is still loading. Please wait." };
      }
      const cardNumber = elements.getElement(CardNumberElement);
      if (!cardNumber) {
        return { errorMessage: "Card input is unavailable. Please refresh the page." };
      }
      const result = await stripe.confirmCardPayment(clientSecret, {
        payment_method: {
          card: cardNumber,
          billing_details: {
            name: cardholderName,
            email,
          },
        },
      });
      if (result.error) {
        return {
          errorMessage:
            result.error.message ||
            "Your card could not be authenticated. Please check your details or try another card.",
        };
      }
      return {};
    },
    async handleCardAction(clientSecret: string) {
      if (!stripe) {
        return { errorMessage: "Secure card form is still loading." };
      }
      const result = await stripe.handleCardAction(clientSecret);
      if (result.error) {
        return {
          errorMessage:
            result.error.message ||
            "Card authentication was not completed. Please try again or use another card.",
        };
      }
      return {};
    },
    renderCardFields(disabled: boolean) {
      return (
        <div className="space-y-4">
          <div>
            <label
              htmlFor="stripe-card-number"
              className="mb-1.5 block text-sm font-medium text-foreground"
            >
              {t.cardNumberLabel}
            </label>
            <div
              id="stripe-card-number"
              className="rounded-xl border border-border bg-background px-3.5 py-3 focus-within:border-primary focus-within:ring-2 focus-within:ring-primary/30"
            >
              <CardNumberElement
                options={{ style: elementStyle, disabled, showIcon: true }}
                onChange={(e) =>
                  setCardState((prev) => ({
                    ...prev,
                    numberComplete: e.complete,
                    numberError: e.error ? e.error.message : null,
                  }))
                }
              />
            </div>
            {cardState.numberError && (
              <p role="alert" className="mt-1 text-xs text-danger">
                {cardState.numberError}
              </p>
            )}
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label
                htmlFor="stripe-card-expiry"
                className="mb-1.5 block text-sm font-medium text-foreground"
              >
                {t.expiryLabel}
              </label>
              <div
                id="stripe-card-expiry"
                className="rounded-xl border border-border bg-background px-3.5 py-3 focus-within:border-primary focus-within:ring-2 focus-within:ring-primary/30"
              >
                <CardExpiryElement
                  options={{ style: elementStyle, disabled }}
                  onChange={(e) =>
                    setCardState((prev) => ({
                      ...prev,
                      expiryComplete: e.complete,
                      expiryError: e.error ? e.error.message : null,
                    }))
                  }
                />
              </div>
              {cardState.expiryError && (
                <p role="alert" className="mt-1 text-xs text-danger">
                  {cardState.expiryError}
                </p>
              )}
            </div>

            <div>
              <label
                htmlFor="stripe-card-cvc"
                className="mb-1.5 block text-sm font-medium text-foreground"
              >
                {t.cvvLabel}
              </label>
              <div
                id="stripe-card-cvc"
                className="rounded-xl border border-border bg-background px-3.5 py-3 focus-within:border-primary focus-within:ring-2 focus-within:ring-primary/30"
              >
                <CardCvcElement
                  options={{ style: elementStyle, disabled }}
                  onChange={(e) =>
                    setCardState((prev) => ({
                      ...prev,
                      cvcComplete: e.complete,
                      cvcError: e.error ? e.error.message : null,
                    }))
                  }
                />
              </div>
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

export function StripeElementsProvider({ children }: InnerProps) {
  const stripePromise = useMemo(() => getStripePromise(), []);
  return (
    <Elements stripe={stripePromise}>
      <StripeElementsInner>{children}</StripeElementsInner>
    </Elements>
  );
}
