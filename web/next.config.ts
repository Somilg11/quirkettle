import type { NextConfig } from "next";

// Read at build time: Next bakes rewrite destinations into the build.
const api = process.env.QUIRKETTLE_API ?? "http://127.0.0.1:8787";

const config: NextConfig = {
  // A second instance can build without disturbing one that is running.
  distDir: process.env.QUIRKETTLE_DIST || ".next",
  output: process.env.QUIRKETTLE_STANDALONE ? "standalone" : undefined,
  poweredByHeader: false,
  devIndicators: false,
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${api}/api/:path*` }];
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "no-referrer" },
        ],
      },
    ];
  },
};

export default config;
