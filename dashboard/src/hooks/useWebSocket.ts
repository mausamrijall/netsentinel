import { useEffect, useRef, useCallback } from 'react'
import { Anomaly } from '../types'

interface UseWebSocketOptions {
  token?: string
  onMessage?: (data: Anomaly) => void
  onError?: (error: string) => void
  onConnect?: () => void
  onDisconnect?: () => void
}

export function useWebSocket(options: UseWebSocketOptions = {}) {
  const ws = useRef<WebSocket | null>(null)
  const reconnectAttempts = useRef(0)
  const maxReconnectAttempts = 5
  const reconnectDelay = useRef(1000)

  const connect = useCallback(() => {
    if (typeof window === 'undefined') return

    const wsURL = process.env.NEXT_PUBLIC_WS_URL || 'ws://localhost:8080/ws/alerts'
    // Prefer the short-lived token minted by /api/v1/auth, falling back to the
    // agent API key. The server accepts either in the query string.
    const token = options.token || localStorage.getItem('auth_token') || process.env.NEXT_PUBLIC_API_KEY

    if (!token) {
      options.onError?.('No authentication token available')
      return
    }

    try {
      const url = `${wsURL}?token=${encodeURIComponent(token)}`
      ws.current = new WebSocket(url)

      ws.current.onopen = () => {
        console.log('WebSocket connected')
        reconnectAttempts.current = 0
        reconnectDelay.current = 1000
        options.onConnect?.()
      }

      ws.current.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data) as Anomaly
          options.onMessage?.(data)
        } catch (err) {
          console.error('Failed to parse WebSocket message:', err)
        }
      }

      ws.current.onerror = (event) => {
        console.error('WebSocket error:', event)
        options.onError?.('WebSocket connection error')
      }

      ws.current.onclose = () => {
        console.log('WebSocket disconnected')
        options.onDisconnect?.()

        // Attempt reconnection
        if (reconnectAttempts.current < maxReconnectAttempts) {
          reconnectAttempts.current++
          setTimeout(
            () => connect(),
            reconnectDelay.current * Math.pow(2, reconnectAttempts.current - 1)
          )
        }
      }
    } catch (err) {
      options.onError?.(err instanceof Error ? err.message : 'Failed to connect')
    }
  }, [options])

  const disconnect = useCallback(() => {
    if (ws.current) {
      ws.current.close()
      ws.current = null
    }
  }, [])

  const send = useCallback((data: unknown) => {
    if (ws.current?.readyState === WebSocket.OPEN) {
      ws.current.send(JSON.stringify(data))
    }
  }, [])

  useEffect(() => {
    connect()
    return () => disconnect()
  }, [connect, disconnect])

  return { send, disconnect }
}
