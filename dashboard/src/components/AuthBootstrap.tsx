'use client'

import { useEffect } from 'react'
import { ensureToken } from '@/lib/auth'

// AuthBootstrap exchanges the agent API key for a short-lived token on first
// load. It renders nothing; it only primes localStorage so the API and
// WebSocket hooks can authenticate. Server reachability is not required: the
// hooks fall back to the API key when no token could be minted.
export default function AuthBootstrap() {
  useEffect(() => {
    ensureToken()
  }, [])

  return null
}
