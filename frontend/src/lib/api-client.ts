import type {
  AdminOverviewResponse,
  ApiErrorEnvelope,
  CatalogResponse,
  CheckoutSessionResponse,
  CreatePaymentIntentResponse,
  OrderItem,
  PaymentStatusResponse,
} from "@/types/payment";

export class ApiClientError extends Error {
  status: number;
  code: string;
  fields?: Record<string, string>;

  constructor(status: number, code: string, message: string, fields?: Record<string, string>) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

export function generateIdempotencyKey(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return `idem_${crypto.randomUUID()}`;
  }
  return `idem_${Date.now()}_${Math.random().toString(36).slice(2, 12)}`;
}

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: "same-origin",
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers || {}),
    },
  });

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!res.ok) {
    const env = (data || {}) as ApiErrorEnvelope;
    throw new ApiClientError(
      res.status,
      env.error?.code || "REQUEST_FAILED",
      env.error?.message || "Something went wrong. Please try again.",
      env.error?.fields
    );
  }

  return data as T;
}

export async function fetchCatalogSKUs(params?: {
  q?: string;
  category?: string;
  minPriceMinor?: number;
  maxPriceMinor?: number;
  limit?: number;
  offset?: number;
}): Promise<CatalogResponse> {
  const sp = new URLSearchParams();
  if (params?.q) sp.set("q", params.q);
  if (params?.category) sp.set("category", params.category);
  if (params?.minPriceMinor !== undefined) sp.set("minPriceMinor", String(params.minPriceMinor));
  if (params?.maxPriceMinor !== undefined) sp.set("maxPriceMinor", String(params.maxPriceMinor));
  sp.set("limit", String(params?.limit ?? 120));
  if (params?.offset) sp.set("offset", String(params.offset));
  return requestJSON<CatalogResponse>(`/api/v1/catalog/skus?${sp.toString()}`, {
    method: "GET",
  });
}

export async function bootstrapCheckoutSession(payload?: {
  skuId?: string;
  items?: Array<{ skuId: string; quantity: number }>;
  startNew?: boolean;
}): Promise<CheckoutSessionResponse> {
  return requestJSON<CheckoutSessionResponse>("/api/v1/checkout/session", {
    method: "POST",
    body: JSON.stringify(payload || {}),
  });
}

export async function createPaymentIntent(
  payload: {
    orderId: string;
    cardholderName: string;
    email: string;
  },
  idempotencyKey: string
): Promise<CreatePaymentIntentResponse> {
  return requestJSON<CreatePaymentIntentResponse>("/api/v1/payments/intents", {
    method: "POST",
    headers: {
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify(payload),
  });
}

export async function fetchPaymentStatus(transactionId: string): Promise<PaymentStatusResponse> {
  return requestJSON<PaymentStatusResponse>(`/api/v1/payments/${encodeURIComponent(transactionId)}`, {
    method: "GET",
    cache: "no-store",
  });
}

export interface SendReceiptEmailResponse {
  sent: boolean;
  deliveryMode: "resend" | "smtp" | "preview";
  recipient: string;
  receiptUrl: string;
  pdfUrl: string;
}

export interface SignedReceiptResponse {
  transactionId: string;
  orderId: string;
  itemName: string;
  items?: OrderItem[];
  status: "succeeded";
  amountMinor: number;
  currency: "thb";
  cardholderName: string;
  email: string;
  cardBrand: string | null;
  cardLast4: string | null;
  updatedAt: string;
  pdfDownloadPath: string;
}

export async function sendReceiptEmail(
  transactionId: string
): Promise<SendReceiptEmailResponse> {
  return requestJSON<SendReceiptEmailResponse>(
    `/api/v1/payments/${encodeURIComponent(transactionId)}/receipt/email`,
    {
      method: "POST",
    }
  );
}

export async function fetchSignedReceipt(
  transactionId: string,
  token?: string
): Promise<SignedReceiptResponse> {
  const qs = token ? `?token=${encodeURIComponent(token)}` : "";
  return requestJSON<SignedReceiptResponse>(
    `/api/v1/payments/${encodeURIComponent(transactionId)}/receipt${qs}`,
    {
      method: "GET",
      cache: "no-store",
    }
  );
}

export async function adminLogin(password: string): Promise<{ authenticated: boolean; canClearTestData: boolean }> {
  return requestJSON("/api/v1/admin/login", {
    method: "POST",
    body: JSON.stringify({ password }),
  });
}

export async function adminLogout(): Promise<{ authenticated: boolean }> {
  return requestJSON("/api/v1/admin/logout", {
    method: "POST",
  });
}

export async function fetchAdminOverview(params?: {
  status?: string;
  q?: string;
  limit?: number;
}): Promise<AdminOverviewResponse> {
  const sp = new URLSearchParams();
  if (params?.status) sp.set("status", params.status);
  if (params?.q) sp.set("q", params.q);
  if (params?.limit) sp.set("limit", String(params.limit));
  const qs = sp.toString();
  return requestJSON<AdminOverviewResponse>(`/api/v1/admin/overview${qs ? `?${qs}` : ""}`, {
    method: "GET",
    cache: "no-store",
  });
}

interface TestDataDeletionCounts {
  orders: number;
  payments: number;
  idempotencyKeys: number;
  webhookEvents: number;
}

export async function adminClearTestData(): Promise<{ cleared: TestDataDeletionCounts }> {
  return requestJSON("/api/v1/admin/clear-test-data", {
    method: "POST",
    body: JSON.stringify({ confirm: "CLEAR_TEST_DATA" }),
  });
}

export async function adminDeleteTestOrders(
  orderIds: string[],
): Promise<{ deleted: TestDataDeletionCounts }> {
  return requestJSON("/api/v1/admin/delete-test-orders", {
    method: "POST",
    body: JSON.stringify({ confirm: "DELETE_TEST_ORDERS", orderIds }),
  });
}
