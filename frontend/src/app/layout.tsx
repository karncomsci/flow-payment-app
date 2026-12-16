import type { Metadata } from "next";
import { headers } from "next/headers";
import { LanguageProvider } from "@/lib/i18n";
import "./globals.css";

export const metadata: Metadata = {
  title: "Flow Payment — Guest Card Checkout (THB)",
  description:
    "PCI-DSS scope-minimized Guest Card Checkout in Thai Baht (THB) powered by Stripe Split Elements.",
};

export default async function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  // Reading request headers opts the layout into per-request dynamic rendering so Next.js
  // automatically attaches the per-request CSP nonce to framework <script> tags.
  const nonce = (await headers()).get("x-nonce") ?? undefined;

  return (
    <html lang="en" suppressHydrationWarning data-nonce={nonce ? "present" : undefined}>
      <body
        suppressHydrationWarning
        className="min-h-screen bg-background text-foreground antialiased selection:bg-primary/15 selection:text-primary"
      >
        <LanguageProvider>{children}</LanguageProvider>
      </body>
    </html>
  );
}
