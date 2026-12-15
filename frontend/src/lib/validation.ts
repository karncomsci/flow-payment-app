import { z } from "zod";

const ALLOWED_NAME_REGEX = /^[\p{L}\p{M} .-]+$/u;
const HAS_LETTER_REGEX = /\p{L}/u;

export function normalizeCardholderName(raw: string): string {
  return raw.normalize("NFC").trim();
}

export function validateCardholderName(raw: string): string | null {
  const normalized = normalizeCardholderName(raw);
  const codePointLen = [...normalized].length;
  if (codePointLen < 2 || codePointLen > 100) {
    return "Cardholder name must be between 2 and 100 characters.";
  }
  if (!ALLOWED_NAME_REGEX.test(normalized)) {
    return "Cardholder name contains unsupported characters.";
  }
  if (!HAS_LETTER_REGEX.test(normalized)) {
    return "Cardholder name must include at least one letter.";
  }
  return null;
}

export function validateEmail(raw: string): string | null {
  const email = raw.trim().toLowerCase();
  if (!email || email.length > 254) {
    return "Please enter a valid email address.";
  }
  const parsed = z.string().email().max(254).safeParse(email);
  if (!parsed.success) {
    return "Please enter a valid email address.";
  }
  const parts = email.split("@");
  if (parts.length !== 2) {
    return "Please enter a valid email address.";
  }
  const domainPart = parts[1];
  if (
    !domainPart.includes(".") ||
    domainPart.startsWith(".") ||
    domainPart.endsWith(".") ||
    domainPart.includes("..")
  ) {
    return "Please enter a valid email address.";
  }
  const labels = domainPart.split(".");
  if (labels[labels.length - 1].length < 2) {
    return "Please enter a valid email address.";
  }
  return null;
}

export const checkoutInputSchema = z.object({
  cardholderName: z
    .string()
    .transform((v) => normalizeCardholderName(v))
    .superRefine((v, ctx) => {
      const err = validateCardholderName(v);
      if (err) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, message: err });
      }
    }),
  email: z
    .string()
    .transform((v) => v.trim().toLowerCase())
    .superRefine((v, ctx) => {
      const err = validateEmail(v);
      if (err) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, message: err });
      }
    }),
});
