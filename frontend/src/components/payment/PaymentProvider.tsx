"use client";

import type { ReactNode } from "react";
import {
  StripeElementsProvider,
  type PaymentAdapterContextValue,
} from "@/components/payment/StripeElementsProvider";
import { MockCardProvider } from "@/components/payment/MockCardInputs";

interface PaymentProviderProps {
  children: (adapter: PaymentAdapterContextValue) => ReactNode;
}

/**
 * Literal env branch enables dead-code elimination / tree-shaking of MockCardProvider
 * in production builds where NEXT_PUBLIC_E2E_MOCK_STRIPE !== "true".
 */
export function PaymentProvider({ children }: PaymentProviderProps) {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_STRIPE === "true") {
    return <MockCardProvider>{children}</MockCardProvider>;
  }
  return <StripeElementsProvider>{children}</StripeElementsProvider>;
}
