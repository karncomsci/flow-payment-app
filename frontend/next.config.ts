import type { NextConfig } from "next";

// Fail-closed build-time guard: NEVER allow mock Stripe mode on Vercel or production builds.
const isMockStripe = process.env.NEXT_PUBLIC_E2E_MOCK_STRIPE === "true";
const isVercel = process.env.VERCEL === "1";
const isProdEnv = process.env.APP_ENV === "production";

if (isMockStripe && (isVercel || isProdEnv)) {
  throw new Error(
    "FATAL SECURITY GUARD: NEXT_PUBLIC_E2E_MOCK_STRIPE=true is strictly forbidden when VERCEL=1 or APP_ENV=production."
  );
}

const backendOrigin = (
  process.env.BACKEND_API_ORIGIN || "http://127.0.0.1:8080"
).replace(/\/+$/, "");

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  async rewrites() {
    return [
      {
        source: "/api/v1/:path*",
        destination: `${backendOrigin}/api/v1/:path*`,
      },
      {
        source: "/health",
        destination: `${backendOrigin}/health`,
      },
    ];
  },
};

export default nextConfig;
