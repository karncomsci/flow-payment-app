import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Flow Payment — Guest Card Checkout (THB)",
  description:
    "PCI-DSS scope-minimized Guest Card Checkout in Thai Baht (THB) powered by Stripe Split Elements.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body
        suppressHydrationWarning
        className="min-h-screen bg-background text-foreground antialiased selection:bg-primary/15 selection:text-primary"
      >
        {children}
      </body>
    </html>
  );
}
