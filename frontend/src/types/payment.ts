export type PaymentStatus =
  | "creating"
  | "requires_payment_method"
  | "requires_action"
  | "processing"
  | "succeeded"
  | "canceled"
  | "failed";

export interface CatalogSKU {
  skuId: string;
  name: string;
  category: string;
  description: string;
  amountMinor: number;
  currency: "thb";
}

export interface CatalogResponse {
  items: CatalogSKU[];
  total: number;
  categories: string[];
}

export const MAX_ITEM_QUANTITY = 99;

export interface OrderItem {
  skuId: string;
  name: string;
  quantity: number;
  unitAmountMinor: number;
  lineAmountMinor: number;
  currency: "thb";
}

export interface CheckoutSessionResponse {
  orderId: string;
  skuId: string;
  itemName: string;
  description?: string;
  items: OrderItem[];
  amountMinor: number;
  currency: "thb";
  status: "unpaid" | "paid";
  activeTransactionId: string | null;
}

export interface CreatePaymentIntentResponse {
  transactionId: string;
  orderId: string;
  clientSecret: string | null;
  amountMinor: number;
  currency: "thb";
  status: PaymentStatus;
}

export interface PaymentStatusResponse {
  transactionId: string;
  orderId: string;
  status: PaymentStatus;
  amountMinor: number;
  currency: "thb";
  cardholderName: string;
  email: string;
  cardBrand: string | null;
  cardLast4: string | null;
  failureMessage: string | null;
  updatedAt: string;
}

export interface ApiErrorEnvelope {
  error?: {
    code?: string;
    message?: string;
    fields?: Record<string, string>;
  };
}

export interface AdminSummary {
  totalOrders: number;
  paidOrders: number;
  unpaidOrders: number;
  totalRevenueMinor: number;
  currency: "thb";
  canClearTestData: boolean;
}

export interface AdminOrderRow {
  orderId: string;
  skuId: string;
  itemName: string;
  items?: OrderItem[];
  amountMinor: number;
  currency: "thb";
  status: "unpaid" | "paid";
  createdAt: string;
  updatedAt: string;
}

export interface AdminPaymentRow {
  transactionId: string;
  orderId: string;
  status: PaymentStatus;
  amountMinor: number;
  currency: "thb";
  cardholderName: string;
  email: string;
  cardBrand: string | null;
  cardLast4: string | null;
  failureCode: string | null;
  failureMessage: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface AdminWebhookEventRow {
  eventId: string;
  eventType: string;
  paymentId: string | null;
  stripeCreatedAt: number;
  processedAt: string;
}

export interface AdminOverviewResponse {
  summary: AdminSummary;
  orders: AdminOrderRow[];
  payments: AdminPaymentRow[];
  webhookEvents: AdminWebhookEventRow[];
}

export function formatTHB(amountMinor: number): string {
  const baht = amountMinor / 100;
  return `฿${baht.toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })} THB`;
}
