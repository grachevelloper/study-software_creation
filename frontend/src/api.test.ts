import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './api'
const response = (body: unknown, status = 200) =>
  new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
afterEach(() => vi.unstubAllGlobals())
describe('API client', () => {
  it('sends same-origin cookies and JSON, supports empty responses', async () => {
    const fetch = vi.fn().mockResolvedValue(response(null, 204))
    vi.stubGlobal('fetch', fetch)
    expect(await api('/notes/id', 'DELETE', { confirm: true })).toBeUndefined()
    expect(fetch).toHaveBeenCalledWith(
      '/api/notes/id',
      expect.objectContaining({ credentials: 'same-origin', body: '{"confirm":true}' }),
    )
  })
  it('refreshes once and retries an expired session', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(response({}, 401))
      .mockResolvedValueOnce(response({}))
      .mockResolvedValueOnce(response({ id: 'user' }))
    vi.stubGlobal('fetch', fetch)
    expect(await api('/users/me')).toEqual({ id: 'user' })
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(fetch.mock.calls[1][0]).toBe('/api/auth/refresh')
  })
  it('shares one concurrent refresh and propagates 401 if renewal fails', async () => {
    const fetch = vi.fn().mockResolvedValue(response({ error: 'expired' }, 401))
    vi.stubGlobal('fetch', fetch)
    const results = await Promise.allSettled([api('/users/me'), api('/notes')])
    expect(results.every((r) => r.status === 'rejected')).toBe(true)
    expect(fetch.mock.calls.filter(([url]) => url === '/api/auth/refresh')).toHaveLength(1)
  })
  it('does not refresh login failures, reports conflicts and network loss', async () => {
    const fetch = vi.fn().mockResolvedValue(response({ error: 'wrong password' }, 401))
    vi.stubGlobal('fetch', fetch)
    await expect(api('/auth/login', 'POST', {})).rejects.toThrow('wrong password')
    expect(fetch).toHaveBeenCalledTimes(1)
    fetch.mockResolvedValue(response({ error: 'conflict' }, 409))
    await expect(api('/notes/id', 'PUT', {})).rejects.toMatchObject({ status: 409 })
    fetch.mockRejectedValue(new Error('offline'))
    await expect(api('/notes')).rejects.toBeInstanceOf(ApiError)
  })
  it('handles non-JSON errors and refresh network failures', async () => {
    const fetch = vi.fn().mockResolvedValueOnce(new Response('unavailable', { status: 503 }))
    vi.stubGlobal('fetch', fetch)
    await expect(api('/notes')).rejects.toThrow('503')
    fetch.mockResolvedValueOnce(response({}, 401)).mockRejectedValueOnce(new Error('offline'))
    await expect(api('/notes')).rejects.toMatchObject({ status: 401 })
  })
})
