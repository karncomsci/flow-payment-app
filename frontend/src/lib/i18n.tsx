"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

export type Locale = "en" | "th";

const STORAGE_KEY = "flow_lang";

export interface Dictionary {
  // Header & Common
  appTitle: string;
  appSubtitle: string;
  secureSession: string;
  loadingCheckout: string;
  backToCheckout: string;
  backToProducts: string;
  continueToPayment: string;
  selectedItemLabel: string;
  noItemsSelected: string;
  quantityLabel: string;
  decreaseQuantity: string;
  increaseQuantity: string;
  receiptPageTitle: string;
  loadingReceipt: string;
  receiptUnavailable: string;

  // Catalog
  step1Badge: string;
  chooseProduct: string;
  catalogSubtitle: (count: number) => string;
  showingCount: (shown: number, total: number) => string;
  searchCatalogLabel: string;
  searchCatalogPlaceholder: string;
  filterCategoryLabel: string;
  allCategories: string;
  noCatalogMatch: string;
  serverPrice: string;

  // Checkout Form
  step2Badge: string;
  totalDue: string;
  verifyingPayment: string;
  timeoutTitle: string;
  timeoutBodyPrefix: string;
  timeoutBodySuffix: string;
  checkStatusAgain: string;
  checking: string;
  cardholderNameLabel: string;
  emailLabel: string;
  cardNumberLabel: string;
  expiryLabel: string;
  cvvLabel: string;
  submitting: string;
  payButton: (formattedAmount: string) => string;
  completeCardDetailsError: string;
  paymentFailedRetryError: string;
  unableCheckStatusError: string;
  unableProcessPaymentError: string;

  // Receipt
  paymentConfirmed: string;
  receiptVerifiedSubtitle: string;
  statusLabel: string;
  txRefLabel: string;
  itemLabel: string;
  amountPaidLabel: string;
  receiptEmailLabel: string;
  paymentMethodLabel: string;
  cardPaymentFallback: string;
  downloadPdf: string;
  printSavePdf: string;
  emailReceipt: string;
  sending: string;
  startNewOrder: string;
  starting: string;
  signedLinkReady: (recipient: string) => string;
  receiptEmailSent: (recipient: string) => string;
  previewEmailHint: string;
  sentEmailHint: string;
  openSignedPdfLink: string;
  viewPrintableReceiptPage: string;
  copyPdfLink: string;
  copied: string;

  // Admin
  adminKicker: string;
  adminTitle: string;
  signOut: string;
  checkingSession: string;
  adminSignInTitle: string;
  adminSignInSubtitle: string;
  adminPasswordLabel: string;
  signIn: string;
  signingIn: string;
  totalOrders: string;
  paidOrders: string;
  unpaidOrders: string;
  confirmedRevenue: string;
  adminSearchPlaceholder: string;
  allStatuses: string;
  refresh: string;
  refreshing: string;
  clearTestData: string;
  confirmClearTitle: string;
  confirmClearHintPrefix: string;
  confirmClearHintSuffix: string;
  confirmClearBtn: string;
  clearing: string;
  cancel: string;
  paymentsHeading: (count: number) => string;
  ordersHeading: (count: number) => string;
  webhooksHeading: (count: number) => string;
  noPaymentsRecorded: string;
  noOrdersRecorded: string;
  noWebhooksRecorded: string;
  deleteSelectedBtn: (count: number) => string;
  deleteBtn: string;
}

const en: Dictionary = {
  appTitle: "Flow Card Checkout",
  appSubtitle: "Stripe Test Mode · THB Guest Checkout",
  secureSession: "Secure Session",
  loadingCheckout: "Loading checkout...",
  backToCheckout: "Back to Checkout",
  backToProducts: "Back to products",
  continueToPayment: "Continue to Payment",
  selectedItemLabel: "Selected Items",
  noItemsSelected: "Select at least one product to continue.",
  quantityLabel: "Quantity",
  decreaseQuantity: "Decrease quantity",
  increaseQuantity: "Increase quantity",
  receiptPageTitle: "Flow Payment Receipt",
  loadingReceipt: "Loading official receipt...",
  receiptUnavailable: "Receipt unavailable.",

  step1Badge: "Step 1 of 2",
  chooseProduct: "Choose a Product",
  catalogSubtitle: (count) =>
    `Catalog (${count} items)`,
  showingCount: (shown, total) => `Showing ${shown} of ${total}`,
  searchCatalogLabel: "Search catalog items",
  searchCatalogPlaceholder: "Search by item name or SKU...",
  filterCategoryLabel: "Filter by category",
  allCategories: "All Categories",
  noCatalogMatch: "No catalog items match your search.",
  serverPrice: "Price",

  step2Badge: "Step 2 of 2 · Order Summary",
  totalDue: "Total Due",
  verifyingPayment: "Verifying payment...",
  timeoutTitle: "Payment is still being verified",
  timeoutBodyPrefix: "Transaction reference:",
  timeoutBodySuffix:
    ". Do not submit your card again — check the server status below.",
  checkStatusAgain: "Check Status Again",
  checking: "Checking...",
  cardholderNameLabel: "Cardholder Name",
  emailLabel: "Email for Receipt",
  cardNumberLabel: "Card Number",
  expiryLabel: "Expiration Date (MM/YY)",
  cvvLabel: "CVV",
  submitting: "Submitting...",
  payButton: (amount) => `Pay ${amount}`,
  completeCardDetailsError:
    "Please complete all card details (card number, expiration date, and CVV).",
  paymentFailedRetryError:
    "Payment was canceled or failed. Please try again with another card.",
  unableCheckStatusError:
    "Unable to check payment status right now. Please try again.",
  unableProcessPaymentError:
    "Unable to process payment right now. Please try again.",

  paymentConfirmed: "Payment Confirmed",
  receiptVerifiedSubtitle: "Official receipt verified and recorded by the server.",
  statusLabel: "Status",
  txRefLabel: "Transaction Reference",
  itemLabel: "Item",
  amountPaidLabel: "Amount Paid",
  receiptEmailLabel: "Receipt Email",
  paymentMethodLabel: "Payment Method",
  cardPaymentFallback: "Card payment",
  downloadPdf: "Download PDF",
  printSavePdf: "Print / Save PDF",
  emailReceipt: "Email Receipt",
  sending: "Sending...",
  startNewOrder: "Start New Order",
  starting: "Starting...",
  signedLinkReady: (recipient) =>
    `Signed receipt download link ready for ${recipient}`,
  receiptEmailSent: (recipient) => `Receipt email sent to ${recipient}`,
  previewEmailHint:
    "Outbound email provider (Resend/SMTP) is not configured in this environment, so you can open or copy your 7-day signed receipt link directly below:",
  sentEmailHint:
    "A copy of your receipt with a 7-day signed PDF download link has been sent to your inbox.",
  openSignedPdfLink: "Open Signed PDF Link",
  viewPrintableReceiptPage: "View Printable Receipt Page",
  copyPdfLink: "Copy PDF Link",
  copied: "Copied!",

  adminKicker: "Flow Payment Operations",
  adminTitle: "Admin Console",
  signOut: "Sign Out",
  checkingSession: "Checking session...",
  adminSignInTitle: "Admin Sign In",
  adminSignInSubtitle:
    "Enter the server-configured admin password to inspect orders, payments, and webhook events.",
  adminPasswordLabel: "Admin Password",
  signIn: "Sign In",
  signingIn: "Signing in...",
  totalOrders: "Total Orders",
  paidOrders: "Paid Orders",
  unpaidOrders: "Unpaid Orders",
  confirmedRevenue: "Confirmed Revenue",
  adminSearchPlaceholder: "Search ID, name, or email...",
  allStatuses: "All Statuses",
  refresh: "Refresh",
  refreshing: "Refreshing...",
  clearTestData: "Clear Test Data",
  confirmClearTitle:
    "Confirm Test-Mode Data Reset (Catalog SKUs are preserved)",
  confirmClearHintPrefix: "Type",
  confirmClearHintSuffix:
    "below to permanently remove test orders, payments, idempotency keys, and webhook events.",
  confirmClearBtn: "Confirm Clear",
  clearing: "Clearing...",
  cancel: "Cancel",
  paymentsHeading: (count) => `Payments (${count})`,
  ordersHeading: (count) => `Orders (${count})`,
  webhooksHeading: (count) => `Webhook Events (${count})`,
  noPaymentsRecorded: "No payments recorded.",
  noOrdersRecorded: "No orders recorded.",
  noWebhooksRecorded: "No webhook events recorded.",
  deleteSelectedBtn: (count) => `Delete Selected (${count})`,
  deleteBtn: "Delete",
};

const th: Dictionary = {
  appTitle: "Flow ชำระเงินด้วยบัตร",
  appSubtitle: "โหมดทดสอบ Stripe · ชำระเงินสกุลบาท (THB)",
  secureSession: "เซสชันปลอดภัย",
  loadingCheckout: "กำลังโหลดหน้าชำระเงิน...",
  backToCheckout: "กลับหน้าชำระเงิน",
  backToProducts: "กลับหน้าเลือกสินค้า",
  continueToPayment: "ดำเนินการชำระเงิน",
  selectedItemLabel: "สินค้าที่เลือก",
  noItemsSelected: "กรุณาเลือกสินค้าอย่างน้อย 1 รายการ",
  quantityLabel: "จำนวน",
  decreaseQuantity: "ลดจำนวน",
  increaseQuantity: "เพิ่มจำนวน",
  receiptPageTitle: "ใบเสร็จรับเงิน Flow Payment",
  loadingReceipt: "กำลังโหลดใบเสร็จรับเงิน...",
  receiptUnavailable: "ไม่สามารถแสดงใบเสร็จได้",

  step1Badge: "ขั้นตอนที่ 1 จาก 2",
  chooseProduct: "เลือกสินค้า",
  catalogSubtitle: (count) =>
    `รายการสินค้า (${count} รายการ)`,
  showingCount: (shown, total) => `แสดง ${shown} จาก ${total} รายการ`,
  searchCatalogLabel: "ค้นหาสินค้า",
  searchCatalogPlaceholder: "ค้นหาจากชื่อสินค้าหรือรหัส SKU...",
  filterCategoryLabel: "กรองตามหมวดหมู่",
  allCategories: "ทุกหมวดหมู่",
  noCatalogMatch: "ไม่พบสินค้าที่ตรงกับคำค้นหา",
  serverPrice: "ราคา",

  step2Badge: "ขั้นตอนที่ 2 จาก 2 · สรุปคำสั่งซื้อ",
  totalDue: "ยอดชำระทั้งหมด",
  verifyingPayment: "กำลังตรวจสอบยอดชำระ...",
  timeoutTitle: "กำลังรอการยืนยันการชำระเงิน",
  timeoutBodyPrefix: "รหัสอ้างอิงรายการ:",
  timeoutBodySuffix:
    " กรุณาอย่ากดชำระเงินซ้ำ — กดปุ่มด้านล่างเพื่อตรวจสอบสถานะจากเซิร์ฟเวอร์อีกครั้ง",
  checkStatusAgain: "ตรวจสอบสถานะอีกครั้ง",
  checking: "กำลังตรวจสอบ...",
  cardholderNameLabel: "ชื่อผู้ถือบัตร",
  emailLabel: "อีเมลสำหรับรับใบเสร็จ",
  cardNumberLabel: "หมายเลขบัตร",
  expiryLabel: "วันหมดอายุ (MM/YY)",
  cvvLabel: "รหัส CVV",
  submitting: "กำลังส่งข้อมูล...",
  payButton: (amount) => `ชำระเงิน ${amount}`,
  completeCardDetailsError:
    "กรุณากรอกข้อมูลบัตรให้ครบทุกช่อง (หมายเลขบัตร, วันหมดอายุ และ CVV)",
  paymentFailedRetryError:
    "การชำระเงินถูกยกเลิกหรือไม่สำเร็จ กรุณาลองใหม่อีกครั้งด้วยบัตรใบอื่น",
  unableCheckStatusError:
    "ไม่สามารถตรวจสอบสถานะได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง",
  unableProcessPaymentError:
    "ไม่สามารถดำเนินการชำระเงินได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง",

  paymentConfirmed: "ชำระเงินสำเร็จแล้ว",
  receiptVerifiedSubtitle: "ใบเสร็จรับเงินยืนยันและบันทึกโดยเซิร์ฟเวอร์เรียบร้อยแล้ว",
  statusLabel: "สถานะ",
  txRefLabel: "รหัสอ้างอิงรายการ",
  itemLabel: "สินค้า",
  amountPaidLabel: "ยอดที่ชำระ",
  receiptEmailLabel: "อีเมลรับใบเสร็จ",
  paymentMethodLabel: "ช่องทางชำระเงิน",
  cardPaymentFallback: "ชำระด้วยบัตร",
  downloadPdf: "ดาวน์โหลด PDF",
  printSavePdf: "พิมพ์ / บันทึก PDF",
  emailReceipt: "ส่งใบเสร็จทางอีเมล",
  sending: "กำลังส่ง...",
  startNewOrder: "เริ่มคำสั่งซื้อใหม่",
  starting: "กำลังสร้างรายการ...",
  signedLinkReady: (recipient) =>
    `สร้างลิงก์ดาวน์โหลดใบเสร็จสำหรับ ${recipient} เรียบร้อยแล้ว`,
  receiptEmailSent: (recipient) => `ส่งใบเสร็จไปยัง ${recipient} เรียบร้อยแล้ว`,
  previewEmailHint:
    "สภาพแวดล้อมนี้ยังไม่ได้ตั้งค่าผู้ให้บริการส่งอีเมล (Resend/SMTP) คุณสามารถเปิดหรือคัดลอกลิงก์ดาวน์โหลดใบเสร็จแบบลงลายเซ็น (อายุ 7 วัน) ได้ด้านล่าง:",
  sentEmailHint:
    "ระบบได้ส่งใบเสร็จพร้อมลิงก์ดาวน์โหลด PDF (อายุ 7 วัน) ไปยังอีเมลของคุณแล้ว",
  openSignedPdfLink: "เปิดลิงก์ดาวน์โหลด PDF",
  viewPrintableReceiptPage: "เปิดหน้าใบเสร็จสำหรับพิมพ์",
  copyPdfLink: "คัดลอกลิงก์ PDF",
  copied: "คัดลอกแล้ว!",

  adminKicker: "ระบบจัดการ Flow Payment",
  adminTitle: "หน้าผู้ดูแลระบบ (Admin)",
  signOut: "ออกจากระบบ",
  checkingSession: "กำลังตรวจสอบสิทธิ์...",
  adminSignInTitle: "เข้าสู่ระบบผู้ดูแล",
  adminSignInSubtitle:
    "กรอกรหัสผ่านผู้ดูแลระบบเพื่อตรวจสอบคำสั่งซื้อ รายการชำระเงิน และ Webhook Events",
  adminPasswordLabel: "รหัสผ่านผู้ดูแลระบบ",
  signIn: "เข้าสู่ระบบ",
  signingIn: "กำลังเข้าสู่ระบบ...",
  totalOrders: "คำสั่งซื้อทั้งหมด",
  paidOrders: "ชำระเงินแล้ว",
  unpaidOrders: "รอชำระเงิน",
  confirmedRevenue: "ยอดรับชำระรวม",
  adminSearchPlaceholder: "ค้นหา ID, ชื่อ หรืออีเมล...",
  allStatuses: "ทุกสถานะ",
  refresh: "รีเฟรช",
  refreshing: "กำลังโหลด...",
  clearTestData: "ล้างข้อมูลทดสอบทั้งหมด",
  confirmClearTitle:
    "ยืนยันการล้างข้อมูลทดสอบ (รายการสินค้า 120 SKUs จะยังคงอยู่)",
  confirmClearHintPrefix: "พิมพ์",
  confirmClearHintSuffix:
    "ด้านล่างเพื่อลบคำสั่งซื้อ รายการชำระเงิน idempotency keys และ webhook events ทั้งหมด",
  confirmClearBtn: "ยืนยันการล้างข้อมูล",
  clearing: "กำลังล้างข้อมูล...",
  cancel: "ยกเลิก",
  paymentsHeading: (count) => `รายการชำระเงิน (${count})`,
  ordersHeading: (count) => `คำสั่งซื้อ (${count})`,
  webhooksHeading: (count) => `Webhook Events (${count})`,
  noPaymentsRecorded: "ยังไม่มีรายการชำระเงิน",
  noOrdersRecorded: "ยังไม่มีคำสั่งซื้อ",
  noWebhooksRecorded: "ยังไม่มี Webhook Events",
  deleteSelectedBtn: (count) => `ลบที่เลือก (${count})`,
  deleteBtn: "ลบ",
};

const DICTIONARIES: Record<Locale, Dictionary> = { en, th };

const VALIDATION_TH_MAP: Record<string, string> = {
  "Cardholder name must be between 2 and 100 characters.":
    "ชื่อผู้ถือบัตรต้องมีความยาวระหว่าง 2 ถึง 100 ตัวอักษร",
  "Cardholder name contains unsupported characters.":
    "ชื่อผู้ถือบัตรมีอักขระที่ไม่อนุญาต",
  "Cardholder name must include at least one letter.":
    "ชื่อผู้ถือบัตรต้องมีตัวอักษรอย่างน้อย 1 ตัว",
  "Please enter a valid email address.":
    "กรุณากรอกที่อยู่อีเมลให้ถูกต้อง",
};

export function translateValidationMessage(
  msg: string | null,
  locale: Locale
): string | null {
  if (!msg) return null;
  if (locale === "th" && VALIDATION_TH_MAP[msg]) {
    return VALIDATION_TH_MAP[msg];
  }
  return msg;
}

interface LanguageContextValue {
  locale: Locale;
  setLocale: (next: Locale) => void;
  t: Dictionary;
}

const LanguageContext = createContext<LanguageContextValue>({
  locale: "en",
  setLocale: () => {},
  t: en,
});

export function LanguageProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>("en");

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      if (saved === "th" || saved === "en") {
        setLocaleState(saved);
        document.documentElement.lang = saved;
      }
    } catch {
      // Ignore storage access restrictions
    }
  }, []);

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next);
    document.documentElement.lang = next;
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Ignore storage access restrictions
    }
  }, []);

  const value = useMemo<LanguageContextValue>(
    () => ({
      locale,
      setLocale,
      t: DICTIONARIES[locale],
    }),
    [locale, setLocale]
  );

  return (
    <LanguageContext.Provider value={value}>
      {children}
    </LanguageContext.Provider>
  );
}

export function useLanguage(): LanguageContextValue {
  return useContext(LanguageContext);
}
