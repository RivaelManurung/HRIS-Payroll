import { buildSecurityHeaders } from "./security-headers.mjs";

/** @type {import('next').NextConfig} */
const nextConfig = {
  poweredByHeader: false,
  async headers() {
    return [
      {
        source: "/:path*",
        headers: buildSecurityHeaders({
          production: process.env.NODE_ENV === "production",
          apiUrl: process.env.NEXT_PUBLIC_API_URL || "http://localhost:8088",
        }),
      },
    ];
  },
};

export default nextConfig;
