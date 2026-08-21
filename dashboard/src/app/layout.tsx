import type { Metadata } from 'next'
import { Inter } from 'next/font/google'
import AuthBootstrap from '@/components/AuthBootstrap'
import '../globals.css'

const inter = Inter({ subsets: ['latin'] })

export const metadata: Metadata = {
  title: 'NetSentinel Dashboard',
  description: 'Real-time security monitoring for Linux systems',
  icons: {
    icon: '/favicon.ico',
  },
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <html lang="en">
      <body className={`${inter.className} bg-gray-50`}>
        <AuthBootstrap />
        <nav className="bg-white shadow">
          <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
            <div className="flex justify-between h-16">
              <div className="flex items-center">
                <h1 className="text-2xl font-bold text-blue-600">NetSentinel</h1>
              </div>
              <div className="flex items-center gap-4">
                <a
                  href="/docs"
                  className="text-gray-700 hover:text-gray-900"
                >
                  Docs
                </a>
                <div className="w-8 h-8 bg-blue-500 rounded-full" />
              </div>
            </div>
          </div>
        </nav>
        <main className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
          {children}
        </main>
      </body>
    </html>
  )
}
