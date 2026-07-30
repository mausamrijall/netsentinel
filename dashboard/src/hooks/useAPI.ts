import { useState, useCallback } from 'react'
import { APIResponse } from '../types'

interface UseAPIOptions {
  token?: string
}

export function useAPI(options: UseAPIOptions = {}) {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const baseURL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080/api/v1'
  const token = options.token || typeof window !== 'undefined' ? localStorage.getItem('auth_token') : null

  const request = useCallback(
    async <T,>(
      method: 'GET' | 'POST' | 'PUT' | 'DELETE',
      path: string,
      data?: unknown
    ): Promise<T | null> => {
      try {
        setLoading(true)
        setError(null)

        const headers: HeadersInit = {
          'Content-Type': 'application/json',
        }

        if (token) {
          headers['Authorization'] = `Bearer ${token}`
        }

        const url = `${baseURL}${path.startsWith('/') ? '' : '/'}${path}`
        const response = await fetch(url, {
          method,
          headers,
          body: data ? JSON.stringify(data) : undefined,
        })

        if (!response.ok) {
          const errorData = await response.json().catch(() => ({ error: 'Unknown error' }))
          throw new Error(errorData.error || `HTTP ${response.status}`)
        }

        const result: APIResponse<T> = await response.json()

        if (!result.success) {
          throw new Error(result.error || 'Unknown error')
        }

        return result.data || null
      } catch (err) {
        const message = err instanceof Error ? err.message : 'Unknown error'
        setError(message)
        return null
      } finally {
        setLoading(false)
      }
    },
    [baseURL, token]
  )

  const get = useCallback(
    async <T,>(path: string) => request<T>('GET', path),
    [request]
  )

  const post = useCallback(
    async <T,>(path: string, data?: unknown) => request<T>('POST', path, data),
    [request]
  )

  const put = useCallback(
    async <T,>(path: string, data?: unknown) => request<T>('PUT', path, data),
    [request]
  )

  const del = useCallback(
    async <T,>(path: string) => request<T>('DELETE', path),
    [request]
  )

  return { get, post, put, del, loading, error }
}
