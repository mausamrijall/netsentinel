const TOKEN_KEY = 'auth_token'
const TOKEN_EXPIRY_KEY = 'auth_token_expiry'

export function getToken(): string | null {
  if (typeof window === 'undefined') return null

  const token = localStorage.getItem(TOKEN_KEY)
  const expiry = localStorage.getItem(TOKEN_EXPIRY_KEY)

  // Check if token is expired
  if (token && expiry) {
    if (Date.now() > parseInt(expiry, 10)) {
      clearToken()
      return null
    }
  }

  return token
}

export function setToken(token: string, expiryMinutes: number = 1440): void {
  if (typeof window === 'undefined') return

  localStorage.setItem(TOKEN_KEY, token)
  const expiry = Date.now() + expiryMinutes * 60 * 1000
  localStorage.setItem(TOKEN_EXPIRY_KEY, expiry.toString())
}

export function clearToken(): void {
  if (typeof window === 'undefined') return

  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(TOKEN_EXPIRY_KEY)
}

export function isAuthenticated(): boolean {
  return getToken() !== null
}

export function getTimeUntilExpiry(): number {
  if (typeof window === 'undefined') return 0

  const expiry = localStorage.getItem(TOKEN_EXPIRY_KEY)
  if (!expiry) return 0

  const timeLeft = parseInt(expiry, 10) - Date.now()
  return Math.max(0, timeLeft)
}

interface AuthResponse {
  token: string
  expires_at: number
}

// ensureToken mints a short-lived token by exchanging the agent API key from
// .env.local with POST /api/v1/auth. It is a no-op when a valid token already
// exists. The token is stored in localStorage so useAPI/useWebSocket can send
// it; if the exchange fails (e.g. no server), callers fall back to the API key.
export async function ensureToken(): Promise<void> {
  if (typeof window === 'undefined') return
  if (getToken()) return

  const agentID = process.env.NEXT_PUBLIC_AGENT_ID
  const apiKey = process.env.NEXT_PUBLIC_API_KEY
  if (!agentID || !apiKey || apiKey === 'your-api-key-here') return

  const apiUrl = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'

  try {
    const controller = new AbortController()
    const timeoutId = setTimeout(() => controller.abort(), 10000)
    const response = await fetch(`${apiUrl}/api/v1/auth`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ agent_id: agentID, api_key: apiKey }),
      signal: controller.signal,
    })
    clearTimeout(timeoutId)

    if (!response.ok) return

    const envelope = await response.json()
    const data = envelope?.data as AuthResponse | undefined
    if (data?.token) {
      setToken(data.token, 60)
    }
  } catch {
    // Server unreachable: callers fall back to the API key.
  }
}
