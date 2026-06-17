import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cancelJob, login, runInstanceAction } from './api'

function memoryStorage(): Storage {
  const store: Record<string, string> = {}
  return {
    getItem: (k: string) => (k in store ? store[k] : null),
    setItem: (k: string, v: string) => {
      store[k] = String(v)
    },
    removeItem: (k: string) => {
      delete store[k]
    },
    clear: () => {
      for (const k of Object.keys(store)) delete store[k]
    },
    key: () => null,
    length: 0
  } as Storage
}

function jsonResponse(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

beforeEach(() => {
  vi.stubGlobal('localStorage', memoryStorage())
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('runInstanceAction', () => {
  it('posts the confirmed flag and CSRF header', async () => {
    localStorage.setItem('lgsm.csrf', 'tok-123')
    const fetchMock = vi.fn(async () => jsonResponse(202, { id: 'job-1', type: 'stop' }))
    vi.stubGlobal('fetch', fetchMock)

    const job = await runInstanceAction('inst-1', 'stop', true)
    expect(job.id).toBe('job-1')

    const [url, opts] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('/api/instances/inst-1/actions/stop')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(String(opts.body))).toEqual({ confirmed: true })
    expect((opts.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok-123')
  })

  it('throws on a non-ok response', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('boom', { status: 400 })))
    await expect(runInstanceAction('inst-1', 'start')).rejects.toThrow()
  })
})

describe('cancelJob', () => {
  it('posts to the cancel endpoint', async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, { id: 'job-1', status: 'canceled' }))
    vi.stubGlobal('fetch', fetchMock)

    const job = await cancelJob('job-1')
    expect(job.status).toBe('canceled')
    const [url, opts] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('/api/jobs/job-1/cancel')
    expect(opts.method).toBe('POST')
  })
})

describe('login', () => {
  it('stores the CSRF token from the response', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse(200, { authenticated: true, csrfToken: 'csrf-xyz' })))
    const session = await login('admin@example.com', 'supersecret123')
    expect(session.authenticated).toBe(true)
    expect(localStorage.getItem('lgsm.csrf')).toBe('csrf-xyz')
  })
})
