import type { NextConfig } from "next";

const corsOrigin = process.env.CORS_ORIGIN ?? "*";

// allowedDevOrigins matches *hostnames* (no scheme, no port). The dev server
// already allows localhost and the hostname it started with; these wildcard
// patterns cover LAN addresses without naming any specific machine.
// Add more hosts, comma-separated, with DEV_ORIGINS.
// allowedDevOrigins matches *hostnames* (no scheme, no port), where `*` stands
// for exactly one label. Listing one pattern per label count therefore allows
// every host — the equivalent of "*" — without naming any specific machine.
// Extend with DEV_ORIGINS (comma-separated hostnames) if ever needed.
const devOrigins = [
  "*",
  "*.*",
  "*.*.*",
  "*.*.*.*", // any IPv4 address, including the host the server runs on
  "*.*.*.*.*",
  ...(process.env.DEV_ORIGINS
    ? process.env.DEV_ORIGINS.split(",").map((s) => s.trim()).filter(Boolean)
    : []),
];

const nextConfig: NextConfig = {
  cacheComponents: true,
  allowedDevOrigins: devOrigins,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // CORS for the public JSON / Markdown endpoints. Default is every origin;
  // override with CORS_ORIGIN (e.g. "https://onlybash.dev") when needed.
  async headers() {
    return [
      {
        source: "/api/:path*",
        headers: [
          { key: "Access-Control-Allow-Origin", value: corsOrigin },
          { key: "Access-Control-Allow-Methods", value: "GET, POST, OPTIONS" },
          { key: "Access-Control-Allow-Headers", value: "Content-Type" },
          { key: "Vary", value: "Origin" },
        ],
      },
      {
        source: "/:path*",
        headers: [
          { key: "Access-Control-Allow-Origin", value: corsOrigin },
          { key: "Vary", value: "Origin" },
        ],
      },
    ];
  },
};

export default nextConfig;
