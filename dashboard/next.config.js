/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  swcMinify: true,

  // NEXT_PUBLIC_API_URL / NEXT_PUBLIC_WS_URL come from .env.local, which start.sh
  // generates with the detected host IP. An `env` block here would take priority
  // over that file and pin every deployment to localhost.

  // API rewrites for development
  // Note: WebSocket connections use client-side NEXT_PUBLIC_WS_URL (ws:// URLs can't be rewritten)
  async rewrites() {
    if (process.env.NODE_ENV === 'development') {
      return [
        {
          source: '/api/v1/:path*',
          destination: 'http://localhost:8080/api/v1/:path*',
        },
      ]
    }
    return []
  },

  // Security headers
  async headers() {
    return [
      {
        source: '/(.*)',
        headers: [
          {
            key: 'X-Content-Type-Options',
            value: 'nosniff',
          },
          {
            key: 'X-Frame-Options',
            value: 'DENY',
          },
          {
            key: 'X-XSS-Protection',
            value: '1; mode=block',
          },
        ],
      },
    ]
  },
}

module.exports = nextConfig
