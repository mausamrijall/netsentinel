/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  swcMinify: true,

  // NEXT_PUBLIC_API_URL / NEXT_PUBLIC_WS_URL come from .env.local, which start.sh
  // generates with the detected host IP. An `env` block here would take priority
  // over that file and pin every deployment to localhost.
  experimental: {
    // Allow the preview platform's wildcard host so dev servers are reachable
    // from *.monkeycode-ai.live preview URLs.
    allowedHosts: ['.monkeycode-ai.live'],
  },

  // API rewrites for development: forward /api/v1 to the control plane.
  // NEXT_PUBLIC_API_URL (set in .env.local by start.sh) wins over the localhost
  // default so remote deployments work too. WebSocket connections use the
  // client-side NEXT_PUBLIC_WS_URL since ws:// URLs can't be rewritten.
  async rewrites() {
    if (process.env.NODE_ENV === 'development') {
      const target = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'
      return [
        {
          source: '/api/v1/:path*',
          destination: `${target}/api/v1/:path*`,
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
