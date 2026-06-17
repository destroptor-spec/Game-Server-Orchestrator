import type { DashboardSnapshot, FileEntry, Host, Instance, Job, NotificationChannel, Schedule, Update, User } from './types'

const now = new Date()
const iso = (minutesAgo = 0) => new Date(now.getTime() - minutesAgo * 60_000).toISOString()

export const mockSnapshot: DashboardSnapshot = {
  users: [
    { id: 'usr-local-admin', name: 'Local Admin', email: 'admin@example.local', role: 'admin', createdAt: iso(900), updatedAt: iso(30) },
    { id: 'usr-ops', name: 'Ops Desk', email: 'ops@example.local', role: 'operator', createdAt: iso(600), updatedAt: iso(60) }
  ],
  hosts: [
    {
      id: 'host-edge-01',
      name: 'edge-01',
      address: '10.10.4.21',
      sshPort: 22,
      username: 'lgsm-provisioner',
      accessMode: 'sudo-provisioner',
      labels: { region: 'ams', tier: 'production' },
      health: 'healthy',
      os: 'Ubuntu 24.04 LTS',
      kernel: '6.8',
      diskFreeGb: 412,
      cpuPercent: 18,
      memoryPercent: 44,
      lastCheckedAt: iso(3),
      createdAt: iso(1440),
      updatedAt: iso(3)
    },
    {
      id: 'host-edge-02',
      name: 'edge-02',
      address: '10.10.4.22',
      sshPort: 22,
      username: 'lgsm-provisioner',
      accessMode: 'sudo-provisioner',
      labels: { region: 'fra', tier: 'staging' },
      health: 'degraded',
      os: 'Debian 12',
      kernel: '6.1',
      diskFreeGb: 89,
      cpuPercent: 61,
      memoryPercent: 72,
      lastCheckedAt: iso(14),
      createdAt: iso(1400),
      updatedAt: iso(14)
    }
  ],
  games: [
    { id: 'cs2', name: 'Counter-Strike 2', scriptName: 'cs2server', steamAppId: '730', defaultPort: 27015, tags: ['steamcmd', 'source2'] },
    { id: 'rust', name: 'Rust', scriptName: 'rustserver', steamAppId: '258550', defaultPort: 28015, tags: ['steamcmd', 'survival'] },
    { id: 'valheim', name: 'Valheim', scriptName: 'vhserver', steamAppId: '896660', defaultPort: 2456, tags: ['steamcmd', 'survival'] }
  ],
  instances: [
    {
      id: 'inst-cs2-alpha',
      hostId: 'host-edge-01',
      name: 'CS2 Alpha',
      gameId: 'cs2',
      linuxUser: 'cs2server',
      installPath: '/home/cs2server',
      scriptName: 'cs2server',
      configPath: '/home/cs2server/lgsm/config-lgsm/cs2server/cs2server.cfg',
      status: 'online',
      ports: [{ name: 'game', protocol: 'udp', number: 27015 }, { name: 'query', protocol: 'udp', number: 27016 }],
      allowedRoots: [
        { name: 'LinuxGSM config', path: '/home/cs2server/lgsm/config-lgsm/cs2server', readOnly: false },
        { name: 'serverfiles', path: '/home/cs2server/serverfiles', readOnly: false },
        { name: 'logs', path: '/home/cs2server/log', readOnly: true },
        { name: 'backups', path: '/home/cs2server/lgsm/backup', readOnly: false }
      ],
      players: { online: 8, max: 24 },
      maintenance: { mode: 'window', window: 'Sun 03:00-05:00', timezone: 'Europe/Copenhagen', autoApply: false },
      configSnapshot: { defaultmap: 'de_nuke', maxplayers: '24', tickrate: '128', gslt: '********' },
      createdAt: iso(1380),
      updatedAt: iso(8)
    },
    {
      id: 'inst-rust-main',
      hostId: 'host-edge-02',
      name: 'Rust Main',
      gameId: 'rust',
      linuxUser: 'rustserver',
      installPath: '/home/rustserver',
      scriptName: 'rustserver',
      configPath: '/home/rustserver/lgsm/config-lgsm/rustserver/rustserver.cfg',
      status: 'updating',
      ports: [{ name: 'game', protocol: 'udp', number: 28015 }, { name: 'rcon', protocol: 'tcp', number: 28016 }],
      allowedRoots: [
        { name: 'LinuxGSM config', path: '/home/rustserver/lgsm/config-lgsm/rustserver', readOnly: false },
        { name: 'serverfiles', path: '/home/rustserver/serverfiles', readOnly: false },
        { name: 'oxide', path: '/home/rustserver/serverfiles/oxide', readOnly: false }
      ],
      players: { online: 42, max: 100 },
      maintenance: { mode: 'window', window: 'Tue 04:00-06:00', timezone: 'UTC', autoApply: false },
      configSnapshot: { servername: 'Rust Main', maxplayers: '100', seed: '492881' },
      createdAt: iso(1200),
      updatedAt: iso(2)
    }
  ],
  jobs: [
    {
      id: 'job-update-rust',
      type: 'update',
      status: 'running',
      hostId: 'host-edge-02',
      instanceId: 'inst-rust-main',
      command: "cd '/home/rustserver' && ./'rustserver' 'update'",
      dangerous: false,
      confirmed: true,
      startedAt: iso(2),
      createdAt: iso(3),
      updatedAt: iso(1),
      logs: [
        { at: iso(2), stream: 'stdout', line: 'Checking for update: Rust Dedicated Server' },
        { at: iso(1), stream: 'stdout', line: 'Applying update during maintenance window' }
      ]
    },
    {
      id: 'job-monitor-cs2',
      type: 'monitor',
      status: 'succeeded',
      hostId: 'host-edge-01',
      instanceId: 'inst-cs2-alpha',
      command: "cd '/home/cs2server' && ./'cs2server' 'monitor'",
      dangerous: false,
      confirmed: false,
      exitCode: 0,
      startedAt: iso(12),
      completedAt: iso(11),
      createdAt: iso(12),
      updatedAt: iso(11),
      logs: [{ at: iso(11), stream: 'stdout', line: 'Monitor: server is online' }]
    }
  ],
  schedules: [
    { id: 'sched-monitor', name: 'Monitor all production', action: 'monitor', cron: '*/5 * * * *', timezone: 'Europe/Copenhagen', enabled: true, lastRunAt: iso(11), nextRunAt: iso(-4), createdAt: iso(800), updatedAt: iso(12) },
    { id: 'sched-backup', name: 'Nightly backups', action: 'backup', cron: '20 3 * * *', timezone: 'Europe/Copenhagen', enabled: true, lastRunAt: iso(360), nextRunAt: iso(-840), createdAt: iso(800), updatedAt: iso(360) }
  ],
  updates: [
    { id: 'upd-cs2', instanceId: 'inst-cs2-alpha', gameVersion: 'pending', status: 'detected', detectedAt: iso(120) },
    { id: 'upd-rust', instanceId: 'inst-rust-main', gameVersion: 'applied', status: 'applying', detectedAt: iso(30), approvedAt: iso(10) }
  ],
  notificationChannels: [
    { id: 'chan-discord', name: 'Ops Discord', type: 'discord', enabled: true, severity: 'warning', filters: { tier: 'production' }, createdAt: iso(700), updatedAt: iso(700) },
    { id: 'chan-mail', name: 'Admin email', type: 'email', enabled: true, severity: 'critical', filters: {}, createdAt: iso(700), updatedAt: iso(30) }
  ],
  notifications: [
    { id: 'note-update', type: 'update_available', severity: 'warning', title: 'Update available', body: 'CS2 Alpha has an update pending approval.', hostId: 'host-edge-01', instanceId: 'inst-cs2-alpha', read: false, createdAt: iso(120) },
    { id: 'note-host', type: 'host_degraded', severity: 'warning', title: 'Host degraded', body: 'edge-02 is above the memory threshold.', hostId: 'host-edge-02', read: false, createdAt: iso(14) }
  ],
  audit: [
    { id: 'audit-1', actorId: 'usr-ops', action: 'job.queued', targetType: 'instance', targetId: 'inst-rust-main', ip: '10.0.0.12', metadata: { action: 'update' }, createdAt: iso(3) },
    { id: 'audit-2', actorId: 'usr-local-admin', action: 'instance.config.update', targetType: 'instance', targetId: 'inst-cs2-alpha', ip: '10.0.0.10', metadata: { keys: ['defaultmap'] }, createdAt: iso(45) }
  ]
}

export async function fetchDashboard(): Promise<DashboardSnapshot> {
  const response = await fetch('/api/dashboard', { credentials: 'include' })
  if (!response.ok) {
    throw new Error(`API returned ${response.status}`)
  }
  return response.json()
}

export interface SessionResponse {
  authenticated: boolean
  user?: User
  csrfToken?: string
}

export async function fetchSession(): Promise<SessionResponse> {
  const response = await fetch('/api/auth/session', { credentials: 'include' })
  if (!response.ok) {
    throw new Error(`API returned ${response.status}`)
  }
  const session = (await response.json()) as SessionResponse
  if (session.csrfToken) {
    localStorage.setItem('lgsm.csrf', session.csrfToken)
  }
  return session
}

export async function login(email: string, password: string): Promise<SessionResponse> {
  const response = await fetch('/api/auth/login', {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password })
  })
  if (!response.ok) {
    throw new Error('Login failed')
  }
  const session = (await response.json()) as SessionResponse
  if (session.csrfToken) {
    localStorage.setItem('lgsm.csrf', session.csrfToken)
  }
  return { ...session, authenticated: true }
}

export async function setup(name: string, email: string, password: string): Promise<SessionResponse> {
  const response = await fetch('/api/setup', {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, email, password })
  })
  if (!response.ok) {
    throw new Error(response.status === 409 ? 'Setup is already complete' : 'Setup failed')
  }
  const session = (await response.json()) as SessionResponse
  if (session.csrfToken) {
    localStorage.setItem('lgsm.csrf', session.csrfToken)
  }
  return { ...session, authenticated: true }
}

export async function runInstanceAction(instanceId: string, action: string, confirmed = false): Promise<Job> {
  const response = await fetch(`/api/instances/${instanceId}/actions/${action}`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': localStorage.getItem('lgsm.csrf') ?? '' },
    body: JSON.stringify({ confirmed })
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function createHost(host: Partial<Host>): Promise<Host> {
  const response = await fetch('/api/hosts', {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders(),
    body: JSON.stringify(host)
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function testHost(hostId: string): Promise<Job> {
  const response = await fetch(`/api/hosts/${hostId}/test-ssh`, {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders()
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function createInstance(instance: Partial<Instance>): Promise<Instance> {
  const response = await fetch('/api/instances', {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders(),
    body: JSON.stringify(instance)
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function cancelJob(jobId: string): Promise<Job> {
  const response = await fetch(`/api/jobs/${jobId}/cancel`, {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders()
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function createNotificationChannel(channel: Partial<NotificationChannel>): Promise<NotificationChannel> {
  const response = await fetch('/api/notification-channels', {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders(),
    body: JSON.stringify(channel)
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
  return response.json()
}

export async function testNotificationChannel(channelId: string): Promise<void> {
  const response = await fetch(`/api/notification-channels/${channelId}/test`, {
    method: 'POST',
    credentials: 'include',
    headers: jsonHeaders()
  })
  if (!response.ok) {
    throw new Error(await response.text())
  }
}

export async function fetchFiles(instanceId: string): Promise<FileEntry[]> {
  const response = await fetch(`/api/instances/${instanceId}/files`, { credentials: 'include' })
  if (!response.ok) {
    throw new Error(`API returned ${response.status}`)
  }
  return response.json()
}

function jsonHeaders() {
  return { 'Content-Type': 'application/json', 'X-CSRF-Token': localStorage.getItem('lgsm.csrf') ?? '' }
}

// apiFetch is the shared request helper for the typed client below. It sends
// the session cookie and CSRF header, throws on non-2xx, and parses JSON.
async function apiFetch<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: 'include', headers: jsonHeaders() }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
  }
  const response = await fetch(path, init)
  if (!response.ok) {
    throw new Error((await response.text()) || `API returned ${response.status}`)
  }
  if (response.status === 204) {
    return undefined as T
  }
  const text = await response.text()
  return (text ? JSON.parse(text) : undefined) as T
}

// encodeFilePath encodes each path segment while preserving the slashes that
// the backend's wildcard file routes expect.
export function encodeFilePath(path: string): string {
  return path.split('/').map(encodeURIComponent).join('/')
}

function rootQuery(root?: string): string {
  return root ? `?root=${encodeURIComponent(root)}` : ''
}

export async function logout(): Promise<void> {
  await apiFetch<void>('POST', '/api/auth/logout')
  localStorage.removeItem('lgsm.csrf')
}

// Users
export const createUser = (user: Partial<User> & { password: string }) => apiFetch<User>('POST', '/api/users', user)
export const updateUser = (id: string, patch: Partial<User>) => apiFetch<User>('PATCH', `/api/users/${id}`, patch)
export const deleteUser = (id: string) => apiFetch<void>('DELETE', `/api/users/${id}`)

// Hosts
export const updateHost = (id: string, patch: Partial<Host>) => apiFetch<Host>('PATCH', `/api/hosts/${id}`, patch)
export const deleteHost = (id: string) => apiFetch<void>('DELETE', `/api/hosts/${id}`)
export const scanHost = (id: string) => apiFetch<Job>('POST', `/api/hosts/${id}/scan-lgsm`)

// Instances
export const patchInstanceConfig = (id: string, values: Record<string, string>) =>
  apiFetch<Instance>('PATCH', `/api/instances/${id}/config`, { values })
export const consoleInput = (id: string, command: string) =>
  apiFetch<Job>('POST', `/api/instances/${id}/console/input`, { command })

// Files
export interface FileContent {
  path: string
  content: string
  stderr?: string
}

export const listFiles = (id: string, path?: string, root?: string): Promise<FileEntry[]> => {
  const params = new URLSearchParams()
  if (path) params.set('path', path)
  if (root) params.set('root', root)
  const qs = params.toString()
  return apiFetch<FileEntry[]>('GET', `/api/instances/${id}/files${qs ? `?${qs}` : ''}`)
}
export const readFile = (id: string, path: string, root?: string) =>
  apiFetch<FileContent>('GET', `/api/instances/${id}/files/${encodeFilePath(path)}${rootQuery(root)}`)
export const writeFile = (id: string, path: string, content: string, root?: string) =>
  apiFetch<Job>('PUT', `/api/instances/${id}/files/${encodeFilePath(path)}${rootQuery(root)}`, { content })
export const deleteFile = (id: string, path: string, root?: string, confirmed = true) =>
  apiFetch<Job>('DELETE', `/api/instances/${id}/files/${encodeFilePath(path)}${rootQuery(root)}`, { confirmed })
export const uploadFile = (id: string, path: string, content: string) =>
  apiFetch<Job>('POST', `/api/instances/${id}/files/upload`, { path, content })
export const archivePath = (id: string, path: string, destination?: string) =>
  apiFetch<Job>('POST', `/api/instances/${id}/files/archive`, { path, destination })
export const extractArchive = (id: string, path: string, destination?: string, confirmed = true) =>
  apiFetch<Job>('POST', `/api/instances/${id}/files/extract`, { path, destination, confirmed })

// Schedules
export const createSchedule = (schedule: Partial<Schedule>) => apiFetch<Schedule>('POST', '/api/schedules', schedule)
export const updateSchedule = (id: string, patch: Partial<Schedule>) => apiFetch<Schedule>('PATCH', `/api/schedules/${id}`, patch)
export const deleteSchedule = (id: string) => apiFetch<void>('DELETE', `/api/schedules/${id}`)

// Updates
export const approveUpdate = (id: string, runNow = false) =>
  apiFetch<{ update: Update; job?: Job } | Update>('POST', `/api/updates/${id}/approve`, { runNow })
export const deferUpdate = (id: string, deferredTo: string) =>
  apiFetch<Update>('POST', `/api/updates/${id}/defer`, { deferredTo })

// Notification channels
export const updateNotificationChannel = (id: string, patch: Partial<NotificationChannel>) =>
  apiFetch<NotificationChannel>('PATCH', `/api/notification-channels/${id}`, patch)
export const deleteNotificationChannel = (id: string) =>
  apiFetch<void>('DELETE', `/api/notification-channels/${id}`)

// Jobs
export const getJob = (id: string) => apiFetch<Job>('GET', `/api/jobs/${id}`)

export interface StreamLine {
  at: string
  stream: string
  line: string
}

// streamJobLogs subscribes to a job's live SSE log stream. Returns an
// unsubscribe function. Auth flows through the session cookie.
export function streamJobLogs(jobId: string, onLine: (line: StreamLine) => void, onDone?: (status: string) => void): () => void {
  const source = new EventSource(`/api/jobs/${jobId}/stream`, { withCredentials: true })
  source.addEventListener('line', (event) => {
    try {
      onLine(JSON.parse((event as MessageEvent).data))
    } catch {
      /* ignore malformed frame */
    }
  })
  source.addEventListener('done', (event) => {
    try {
      onDone?.(JSON.parse((event as MessageEvent).data).status)
    } catch {
      /* ignore */
    }
    source.close()
  })
  return () => source.close()
}

// streamConsole subscribes to an instance's live console tail.
export function streamConsole(instanceId: string, onLine: (line: StreamLine) => void): () => void {
  const source = new EventSource(`/api/instances/${instanceId}/console/stream`, { withCredentials: true })
  source.addEventListener('line', (event) => {
    try {
      onLine(JSON.parse((event as MessageEvent).data))
    } catch {
      /* ignore malformed frame */
    }
  })
  return () => source.close()
}
