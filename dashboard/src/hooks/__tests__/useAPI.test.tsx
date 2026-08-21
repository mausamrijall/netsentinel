import { renderHook, act, waitFor } from '@testing-library/react'
import { useAPI } from '../useAPI'

describe('useAPI', () => {
  const originalAPIKey = process.env.NEXT_PUBLIC_API_KEY
  const originalAPIUrl = process.env.NEXT_PUBLIC_API_URL

  afterEach(() => {
    process.env.NEXT_PUBLIC_API_KEY = originalAPIKey
    process.env.NEXT_PUBLIC_API_URL = originalAPIUrl
    localStorage.clear()
  })

  it('fetches data with the envelope unwrapped', async () => {
    process.env.NEXT_PUBLIC_API_URL = 'http://server.test'
    process.env.NEXT_PUBLIC_API_KEY = 'key-1'

    const mockFetch = jest.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ success: true, data: [{ id: 1 }] }),
    })
    global.fetch = mockFetch as unknown as typeof fetch

    const { result } = renderHook(() =>
      useAPI<{ id: number }[]>('/api/v1/nodes', { autoFetch: true, interval: 0 })
    )

    await waitFor(() => expect(result.current.data).toEqual([{ id: 1 }]))

    const [, init] = mockFetch.mock.calls[0]
    expect(init.headers['Authorization']).toBe('Bearer key-1')
  })

  it('post sends JSON body to the given path', async () => {
    process.env.NEXT_PUBLIC_API_URL = 'http://server.test'

    const mockFetch = jest.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ success: true, data: { ok: true } }),
    })
    global.fetch = mockFetch as unknown as typeof fetch

    const { result } = renderHook(() => useAPI())
    await act(async () => {
      await result.current.post('/api/v1/anomalies/7/resolve')
    })

    const [url, init] = mockFetch.mock.calls[0]
    expect(url).toBe('http://server.test/api/v1/anomalies/7/resolve')
    expect(init.method).toBe('POST')
  })

  it('throws on API errors', async () => {
    process.env.NEXT_PUBLIC_API_URL = 'http://server.test'

    const mockFetch = jest.fn().mockResolvedValue({
      ok: false,
      status: 401,
      statusText: 'Unauthorized',
    })
    global.fetch = mockFetch as unknown as typeof fetch

    const { result } = renderHook(() => useAPI())

    await expect(result.current.get('/api/v1/nodes')).rejects.toThrow('401')
  })
})
