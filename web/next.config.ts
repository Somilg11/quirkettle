import type { NextConfig } from "next";

// Read at build time: Next bakes rewrite destinations into the build.
const api = process.env.QUIRKETTLE_API ?? "http://127.0.0.1:8787";
const dev = process.env.NODE_ENV === "development";

// Pages are built once, so their inline scripts cannot carry a nonce. Everything
// else is limited to this origin.
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${dev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data:",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

const config: NextConfig = {
  // A second instance can build without disturbing one that is running.
  distDir: process.env.QUIRKETTLE_DIST || ".next",
  output: process.env.QUIRKETTLE_STANDALONE ? "standalone" : undefined,
  poweredByHeader: false,
  devIndicators: false,
  async redirects() {
    return [{ source: "/docs", destination: "/docs/quickstart", permanent: false }];
  },
  async rewrites() {
    return [
      // The API has no login. The proxy hides the visitor's Host from it, so
      // names other than this machine's are refused here. This stops DNS rebinding.
      { source: "/api/:path*", has: [{ type: "host", value: "(127\\.0\\.0\\.1|localhost)" }], destination: `${api}/api/:path*` },
      { source: "/docs/:slug([a-z-]+).md", destination: "/docs-md/:slug" },
    ];
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "Content-Security-Policy", value: csp },
          { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
          { key: "Cross-Origin-Resource-Policy", value: "same-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
          { key: "Referrer-Policy", value: "no-referrer" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
        ],
      },
    ];
  },
};

export default config;
