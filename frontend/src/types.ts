export type Role = 'admin' | 'operator' | 'viewer'
export type HealthState = 'unknown' | 'healthy' | 'degraded' | 'unhealthy'
export type InstanceStatus = 'unknown' | 'online' | 'offline' | 'starting' | 'stopping' | 'updating'
export type JobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'
export type Severity = 'info' | 'warning' | 'critical'

export interface User {
  id: string
  name: string
  email: string
  role: Role
  createdAt: string
  updatedAt: string
}

export interface Host {
  id: string
  name: string
  address: string
  sshPort: number
  username: string
  accessMode: string
  credentialRef?: string
  labels: Record<string, string>
  health: HealthState
  os?: string
  kernel?: string
  diskFreeGb: number
  cpuPercent: number
  memoryPercent: number
  lastCheckedAt?: string
  createdAt: string
  updatedAt: string
}

export interface Game {
  id: string
  name: string
  scriptName: string
  steamAppId?: string
  defaultPort: number
  tags: string[]
}

export interface Port {
  name: string
  protocol: string
  number: number
}

export interface AllowedRoot {
  name: string
  path: string
  readOnly: boolean
}

export interface Instance {
  id: string
  hostId: string
  name: string
  gameId: string
  linuxUser: string
  installPath: string
  scriptName: string
  configPath: string
  status: InstanceStatus
  ports: Port[]
  allowedRoots: AllowedRoot[]
  players: { online: number; max: number }
  maintenance: { mode: string; window: string; timezone: string; autoApply: boolean }
  configSnapshot?: Record<string, string>
  createdAt: string
  updatedAt: string
}

export interface JobLog {
  at: string
  stream: 'stdout' | 'stderr'
  line: string
}

export interface Job {
  id: string
  type: string
  status: JobStatus
  hostId?: string
  instanceId?: string
  actorId?: string
  command?: string
  dangerous: boolean
  confirmed: boolean
  exitCode?: number
  startedAt?: string
  completedAt?: string
  createdAt: string
  updatedAt: string
  logs?: JobLog[]
}

export interface Schedule {
  id: string
  name: string
  action: string
  instanceId?: string
  hostId?: string
  cron: string
  timezone: string
  enabled: boolean
  lastRunAt?: string
  nextRunAt?: string
  createdAt: string
  updatedAt: string
}

export interface Update {
  id: string
  instanceId: string
  gameVersion?: string
  lgsmVersion?: string
  status: string
  detectedAt: string
  approvedAt?: string
  deferredTo?: string
  appliedAt?: string
}

export type NotificationChannelType = 'webhook' | 'discord' | 'slack' | 'telegram' | 'email'

export interface NotificationChannel {
  id: string
  name: string
  type: string
  enabled: boolean
  severity: Severity
  filters?: Record<string, string>
  config?: Record<string, string>
  /** Write-only on input; never returned by the API. */
  secret?: string
  /** True when an encrypted secret is stored for this channel. */
  secretSet?: boolean
  createdAt: string
  updatedAt: string
}

export interface Notification {
  id: string
  type: string
  severity: Severity
  title: string
  body: string
  hostId?: string
  instanceId?: string
  read: boolean
  createdAt: string
}

export interface AuditEvent {
  id: string
  actorId?: string
  action: string
  targetType: string
  targetId?: string
  ip?: string
  metadata?: Record<string, unknown>
  createdAt: string
}

export interface FileEntry {
  name: string
  path: string
  type: 'file' | 'directory'
  size: number
  mode: string
  owner: string
  group: string
  modified: string
  readOnly: boolean
}

export interface DashboardSnapshot {
  users: User[]
  hosts: Host[]
  games: Game[]
  instances: Instance[]
  jobs: Job[]
  schedules: Schedule[]
  updates: Update[]
  notificationChannels: NotificationChannel[]
  notifications: Notification[]
  audit: AuditEvent[]
}
