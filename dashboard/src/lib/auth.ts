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
