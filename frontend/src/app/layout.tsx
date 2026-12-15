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
    <html lang="en">
      <body className="min-h-screen bg-background text-foreground antialiased">
        {children}
      </body>
    </html>
  );
}
