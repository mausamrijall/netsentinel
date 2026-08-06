import { useState, useEffect, useCallback } from 'react'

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
}

export function useAPI<T>(
  endpoint: string,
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
  const apiKey = process.env.NEXT_PUBLIC_API_KEY

  const fetchData = useCallback(async () => {
    setLoading(true)
    setError(null)

    try {
      const controller = new AbortController()
      const timeoutId = setTimeout(() => controller.abort(), timeout)

      const headers: HeadersInit = {
        'Content-Type': 'application/json',
      }

      if (apiKey) {
        headers['Authorization'] = `Bearer ${apiKey}`
      }

      const response = await fetch(`${apiUrl}${endpoint}`, {
        method: 'GET',
        headers,
        signal: controller.signal,
      })

      clearTimeout(timeoutId)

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
        setData(result.data ?? null)
      } else {
        setData(result)
      }
      setLastFetched(new Date())
    } catch (err) {
      const error = err instanceof Error ? err : new Error('Unknown error')
      setError(error)
      console.error(`API fetch failed for ${endpoint}:`, error)
    } finally {
      setLoading(false)
    }
  }, [endpoint, apiUrl, apiKey, timeout])

  useEffect(() => {
    if (!autoFetch) return

    // Fetch immediately
    fetchData()

    // Set up interval
    const intervalId = setInterval(fetchData, interval)

    return () => clearInterval(intervalId)
  }, [fetchData, interval, autoFetch])

  return { data, loading, error, refetch: fetchData, lastFetched }
}
