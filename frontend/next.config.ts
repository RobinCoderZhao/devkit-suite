import _createNextIntlPlugin from 'next-intl/plugin';
import type { NextConfig } from "next";

const withNextIntl = _createNextIntlPlugin(
  './src/i18n/request.ts'
);

const nextConfig: NextConfig = {
  async rewrites() {
    // In production, Nginx will proxy these. 
    // This is primarily for local Next.js dev server to proxy to the Go backend.
    return [
      {
        source: '/api/:path*',
        destination: 'http://localhost:8080/api/:path*', // Proxy to Go backend
      },
    ];
  },
};

export default withNextIntl(nextConfig);
