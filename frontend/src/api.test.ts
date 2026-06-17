import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  approveUpdate,
  cancelJob,
  createSchedule,
  deleteUser,
  encodeFilePath,
  login,
  logout,
  patchInstanceConfig,
  runInstanceAction,
  scanHost,
  updateNotificationChannel,
  writeFile
} from './api'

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

describe('encodeFilePath', () => {
  it('encodes segments but keeps slashes', () => {
    expect(encodeFilePath('serverfiles/cfg/my server.cfg')).toBe('serverfiles/cfg/my%20server.cfg')
  })
})

describe('typed client mutations', () => {
  function captureFetch(status = 200, body: unknown = { ok: true }) {
    const mock = vi.fn(async () => jsonResponse(status, body))
    vi.stubGlobal('fetch', mock)
    return mock
  }
  function call(mock: ReturnType<typeof captureFetch>): [string, RequestInit] {
    return mock.mock.calls[0] as unknown as [string, RequestInit]
  }

  it('patchInstanceConfig sends PATCH with values + CSRF', async () => {
    localStorage.setItem('lgsm.csrf', 'tok')
    const mock = captureFetch()
    await patchInstanceConfig('i1', { maxplayers: '24' })
    const [url, opts] = call(mock)
    expect(url).toBe('/api/instances/i1/config')
    expect(opts.method).toBe('PATCH')
    expect(JSON.parse(String(opts.body))).toEqual({ values: { maxplayers: '24' } })
    expect((opts.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok')
  })

  it('deleteUser issues DELETE to the user path', async () => {
    const mock = captureFetch()
    await deleteUser('u9')
    const [url, opts] = call(mock)
    expect(url).toBe('/api/users/u9')
    expect(opts.method).toBe('DELETE')
  })

  it('approveUpdate posts runNow', async () => {
    const mock = captureFetch(200, { status: 'approved' })
    await approveUpdate('upd1', true)
    const [url, opts] = call(mock)
    expect(url).toBe('/api/updates/upd1/approve')
    expect(JSON.parse(String(opts.body))).toEqual({ runNow: true })
  })

  it('createSchedule posts to schedules', async () => {
    const mock = captureFetch(201, { id: 's1' })
    await createSchedule({ name: 'nightly', action: 'backup', cron: '0 3 * * *' })
    const [url, opts] = call(mock)
    expect(url).toBe('/api/schedules')
    expect(opts.method).toBe('POST')
  })

  it('scanHost posts to scan-lgsm', async () => {
    const mock = captureFetch(202, { id: 'job1' })
    await scanHost('h1')
    expect(call(mock)[0]).toBe('/api/hosts/h1/scan-lgsm')
  })

  it('writeFile PUTs to the encoded wildcard path with root query', async () => {
    const mock = captureFetch(202, { id: 'job1' })
    await writeFile('i1', 'cfg/my server.cfg', 'hello', 'serverfiles')
    const [url, opts] = call(mock)
    expect(url).toBe('/api/instances/i1/files/cfg/my%20server.cfg?root=serverfiles')
    expect(opts.method).toBe('PUT')
    expect(JSON.parse(String(opts.body))).toEqual({ content: 'hello' })
  })

  it('updateNotificationChannel PATCHes the channel', async () => {
    const mock = captureFetch(200, { id: 'c1' })
    await updateNotificationChannel('c1', { enabled: false })
    const [url, opts] = call(mock)
    expect(url).toBe('/api/notification-channels/c1')
    expect(opts.method).toBe('PATCH')
  })

  it('logout clears the stored CSRF token', async () => {
    localStorage.setItem('lgsm.csrf', 'tok')
    captureFetch(200, { ok: true })
    await logout()
    expect(localStorage.getItem('lgsm.csrf')).toBeNull()
  })
})
