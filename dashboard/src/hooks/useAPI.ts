import { useState, useEffect, useCallback } from 'react'
import { getToken } from '@/lib/auth'

interface APIOptions {
  interval?: number
  autoFetch?: boolean
  timeout?: number
}

interface APIResponse<T> {
  data: T | null
  loading: boolean
  error: Error | null
  refetch: () => Promise<void>
  lastFetched: Date | null
  get: <R = unknown>(path: string) => Promise<R>
  post: <R = unknown>(path: string, body?: unknown) => Promise<R>
}

// Returns the bearer credential: the short-lived token if one was minted by
// /api/v1/auth, otherwise the agent API key configured in .env.local. The
// server accepts either (token takes precedence; the key is the fallback).
function credential(): string | null {
  const token = getToken()
  if (token) return token
  return process.env.NEXT_PUBLIC_API_KEY || null
}

export function useAPI<T>(
  endpoint?: string,
  options: APIOptions = {}
): APIResponse<T> {
  const {
    interval = 30000, // Default: 30 seconds
    autoFetch = true,
    timeout = 10000, // Default: 10 seconds
  } = options

  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<Error | null>(null)
  const [lastFetched, setLastFetched] = useState<Date | null>(null)

  const apiUrl = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'

  const request = useCallback(
    async <R,>(path: string, init?: RequestInit): Promise<R> => {
      const controller = new AbortController()
      const timeoutId = setTimeout(() => controller.abort(), timeout)

      const headers: HeadersInit = {
        'Content-Type': 'application/json',
        ...(init?.headers ?? {}),
      }

      const key = credential()
      if (key) {
        headers['Authorization'] = `Bearer ${key}`
      }

      try {
        const response = await fetch(`${apiUrl}${path}`, {
          ...init,
          headers,
          signal: controller.signal,
        })

        if (!response.ok) {
          throw new Error(`API Error: ${response.status} ${response.statusText}`)
        }

        const result = await response.json()
        // The REST API wraps every payload as {success, data}. Callers type the
        // result as the payload itself, so returning the envelope makes them call
        // array methods on an object and crash the page.
        if (result && typeof result === 'object' && 'success' in result) {
          if (!result.success) {
            throw new Error(result.error || 'API returned an unsuccessful response')
          }
          return (result.data ?? null) as R
        }
        return result as R
      } finally {
        clearTimeout(timeoutId)
      }
    },
    [apiUrl, timeout]
  )

  const get = useCallback(
    async <R = unknown>(path: string): Promise<R> => {
      const result = await request<R>(path)
      return result
    },
    [request]
  )

  const post = useCallback(
    async <R = unknown>(path: string, body?: unknown): Promise<R> => {
      const result = await request<R>(path, {
        method: 'POST',
        body: body !== undefined ? JSON.stringify(body) : undefined,
      })
      return result
    },
    [request]
  )

  const fetchData = useCallback(async () => {
    setLoading(true)
    setError(null)

    try {
      const result = await get<T>(endpoint)
      setData(result)
      setLastFetched(new Date())
    } catch (err) {
      const error = err instanceof Error ? err : new Error('Unknown error')
      setError(error)
      console.error(`API fetch failed for ${endpoint}:`, error)
    } finally {
      setLoading(false)
    }
  }, [get, endpoint])

  useEffect(() => {
    if (!autoFetch || !endpoint) return

    // Fetch immediately
    fetchData()

    // Set up interval
    const intervalId = setInterval(fetchData, interval)

    return () => clearInterval(intervalId)
  }, [fetchData, interval, autoFetch, endpoint])

  return { data, loading, error, refetch: fetchData, lastFetched, get, post }
}
