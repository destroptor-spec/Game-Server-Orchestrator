import { useEffect, useMemo, useState } from 'react'
import {
  AlertTriangle,
  Bell,
  CalendarClock,
  CheckCircle2,
  Database,
  FolderTree,
  History,
  LockKeyhole,
  Play,
  Plus,
  RotateCw,
  Search,
  Server,
  Shield,
  Square,
  TerminalSquare,
  Upload,
  UserCog,
  Wrench
} from 'lucide-react'
import { approveUpdate, archivePath, cancelJob, consoleInput, createHost, createInstance, createNotificationChannel, createSchedule, deferUpdate, deleteFile, deleteNotificationChannel, deleteSchedule, deleteUser, extractArchive, fetchDashboard, fetchSession, listFiles, login, mockSnapshot, patchInstanceConfig, createUser, readFile, runInstanceAction, setup, streamConsole, streamJobLogs, testHost, testNotificationChannel, updateNotificationChannel, updateSchedule, updateUser, uploadFile, type StreamLine } from './api'
import type { DashboardSnapshot, FileEntry, Host, Instance, Job, JobStatus, NotificationChannel, Role, Schedule, Severity, User } from './types'
import { DANGEROUS_ACTIONS, defaultAllowedRoots, deriveGameDefaults, instanceConfigPath } from './lib/wizard'
import { isArchive, joinRel, parentRel } from './lib/paths'
import { parseKeyValues } from './lib/forms'
import { deriveImportCandidate, parseScanOutput, type ImportCandidate } from './lib/import'
import { deleteHost, getJob, logout, scanHost, updateHost } from './api'

type View = 'fleet' | 'instance' | 'files' | 'updates' | 'jobs' | 'admin'

const statusTone: Record<string, string> = {
  healthy: 'ok',
  online: 'ok',
  succeeded: 'ok',
  degraded: 'warn',
  updating: 'warn',
  running: 'warn',
  detected: 'warn',
  failed: 'danger',
  unhealthy: 'danger',
  offline: 'danger',
  critical: 'danger',
  queued: 'neutral',
  unknown: 'neutral'
}

export default function App() {
  const [snapshot, setSnapshot] = useState<DashboardSnapshot>(mockSnapshot)
  const [source, setSource] = useState<'api' | 'local'>('local')
  const [view, setView] = useState<View>('fleet')
  const [query, setQuery] = useState('')
  const [selectedInstanceId, setSelectedInstanceId] = useState(mockSnapshot.instances[0]?.id ?? '')
  const [selectedJobId, setSelectedJobId] = useState(mockSnapshot.jobs[0]?.id ?? '')
  const [busyAction, setBusyAction] = useState<string | null>(null)
  const [configDraft, setConfigDraft] = useState<Record<string, string>>(mockSnapshot.instances[0]?.configSnapshot ?? {})
  const [authRequired, setAuthRequired] = useState(false)
  const [authMode, setAuthMode] = useState<'login' | 'setup'>('login')
  const [authError, setAuthError] = useState('')
  const [wizardOpen, setWizardOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)

  useEffect(() => {
    fetchSession()
      .then((session) => {
        setSource('api')
        if (!session.authenticated) {
          setAuthRequired(true)
          return undefined
        }
        return loadDashboard()
      })
      .catch(() => {
        setSnapshot(mockSnapshot)
        setSource('local')
      })
  }, [])

  async function loadDashboard() {
    const data = await fetchDashboard()
    setSnapshot(data)
    setAuthRequired(false)
    setAuthError('')
    if (data.instances[0]) {
      setSelectedInstanceId(data.instances[0].id)
      setConfigDraft(data.instances[0].configSnapshot ?? {})
    }
    if (data.jobs[0]) setSelectedJobId(data.jobs[0].id)
  }

  async function handleAuth(values: { name: string; email: string; password: string }) {
    try {
      setAuthError('')
      if (authMode === 'setup') {
        await setup(values.name, values.email, values.password)
      } else {
        await login(values.email, values.password)
      }
      await loadDashboard()
    } catch (error) {
      setAuthError(error instanceof Error ? error.message : 'Authentication failed')
    }
  }

  const instances = useMemo(() => {
    const needle = query.trim().toLowerCase()
    if (!needle) return snapshot.instances
    return snapshot.instances.filter((instance) => {
      const host = snapshot.hosts.find((item) => item.id === instance.hostId)
      return [instance.name, instance.gameId, instance.scriptName, host?.name, host?.address].filter(Boolean).some((value) => value!.toLowerCase().includes(needle))
    })
  }, [query, snapshot.hosts, snapshot.instances])

  const selectedInstance = snapshot.instances.find((item) => item.id === selectedInstanceId) ?? snapshot.instances[0]
  const selectedHost = selectedInstance ? snapshot.hosts.find((host) => host.id === selectedInstance.hostId) : undefined
  const selectedJob = snapshot.jobs.find((job) => job.id === selectedJobId) ?? snapshot.jobs[0]

  useEffect(() => {
    if (selectedInstance) {
      setConfigDraft(selectedInstance.configSnapshot ?? {})
    }
  }, [selectedInstance?.id])

  async function handleAction(action: string, confirmed = false) {
    if (!selectedInstance) return
    setBusyAction(action)
    try {
      const job = await runInstanceAction(selectedInstance.id, action, confirmed)
      setSnapshot((current) => ({ ...current, jobs: [job, ...current.jobs] }))
      setSelectedJobId(job.id)
      setView('jobs')
    } catch {
      const job = localJob(selectedInstance, action, confirmed)
      setSnapshot((current) => ({ ...current, jobs: [job, ...current.jobs] }))
      setSelectedJobId(job.id)
      setView('jobs')
    } finally {
      setBusyAction(null)
    }
  }

  async function handleCancelJob(jobId: string) {
    try {
      const job = await cancelJob(jobId)
      setSnapshot((current) => ({ ...current, jobs: current.jobs.map((item) => (item.id === job.id ? job : item)) }))
    } catch {
      // In local-preview mode there is no backend; mark the job canceled locally.
      setSnapshot((current) => ({
        ...current,
        jobs: current.jobs.map((item) => (item.id === jobId ? { ...item, status: 'canceled' as JobStatus, updatedAt: new Date().toISOString() } : item))
      }))
    }
  }

  // mutateAdmin runs an API call and refreshes from the server in API mode, or
  // applies an optimistic local-snapshot fallback in preview mode.
  async function mutateAdmin(apiCall: () => Promise<unknown>, localUpdate: (snapshot: DashboardSnapshot) => DashboardSnapshot) {
    try {
      await apiCall()
      if (source === 'api') {
        await loadDashboard()
        return
      }
    } catch {
      /* fall through to local update */
    }
    setSnapshot(localUpdate)
  }

  const stamp = () => new Date().toISOString()

  async function handleCreateUser(values: { name: string; email: string; role: Role; password: string }) {
    await mutateAdmin(
      () => createUser(values),
      (s) => ({ ...s, users: [...s.users, { id: `usr-local-${Date.now()}`, name: values.name, email: values.email, role: values.role, createdAt: stamp(), updatedAt: stamp() }] })
    )
  }
  async function handleUpdateUser(id: string, patch: Partial<User>) {
    await mutateAdmin(() => updateUser(id, patch), (s) => ({ ...s, users: s.users.map((u) => (u.id === id ? { ...u, ...patch, updatedAt: stamp() } : u)) }))
  }
  async function handleDeleteUser(id: string) {
    await mutateAdmin(() => deleteUser(id), (s) => ({ ...s, users: s.users.filter((u) => u.id !== id) }))
  }

  async function handleCreateChannel(values: Partial<NotificationChannel>) {
    await mutateAdmin(
      () => createNotificationChannel(values),
      (s) => ({
        ...s,
        notificationChannels: [
          ...s.notificationChannels,
          {
            id: `chan-local-${Date.now()}`,
            name: values.name ?? 'channel',
            type: values.type ?? 'webhook',
            enabled: values.enabled ?? true,
            severity: values.severity ?? 'info',
            filters: values.filters,
            config: values.config,
            secretSet: Boolean(values.secret),
            createdAt: stamp(),
            updatedAt: stamp()
          }
        ]
      })
    )
  }
  async function handleUpdateChannel(id: string, patch: Partial<NotificationChannel>) {
    await mutateAdmin(() => updateNotificationChannel(id, patch), (s) => ({
      ...s,
      notificationChannels: s.notificationChannels.map((c) => (c.id === id ? { ...c, ...patch, secretSet: c.secretSet || Boolean(patch.secret), updatedAt: stamp() } : c))
    }))
  }
  async function handleDeleteChannel(id: string) {
    await mutateAdmin(() => deleteNotificationChannel(id), (s) => ({ ...s, notificationChannels: s.notificationChannels.filter((c) => c.id !== id) }))
  }

  async function handleCreateSchedule(values: Partial<Schedule>) {
    await mutateAdmin(
      () => createSchedule(values),
      (s) => ({
        ...s,
        schedules: [
          ...s.schedules,
          { id: `sched-local-${Date.now()}`, name: values.name ?? 'schedule', action: values.action ?? 'monitor', instanceId: values.instanceId, hostId: values.hostId, cron: values.cron ?? '*/5 * * * *', timezone: values.timezone ?? 'UTC', enabled: true, createdAt: stamp(), updatedAt: stamp() }
        ]
      })
    )
  }
  async function handleToggleSchedule(schedule: Schedule) {
    await mutateAdmin(() => updateSchedule(schedule.id, { enabled: !schedule.enabled }), (s) => ({
      ...s,
      schedules: s.schedules.map((item) => (item.id === schedule.id ? { ...item, enabled: !item.enabled, updatedAt: stamp() } : item))
    }))
  }
  async function handleDeleteSchedule(id: string) {
    await mutateAdmin(() => deleteSchedule(id), (s) => ({ ...s, schedules: s.schedules.filter((item) => item.id !== id) }))
  }

  async function handleLogout() {
    try {
      await logout()
    } catch {
      /* clear local session regardless */
    }
    setAuthRequired(true)
  }

  async function handleTestHost(id: string) {
    try {
      await testHost(id)
      if (source === 'api') {
        await loadDashboard()
        setView('jobs')
      }
    } catch {
      /* local-preview mode has no backend */
    }
  }

  async function handleRenameHost(id: string, name: string) {
    await mutateAdmin(() => updateHost(id, { name }), (s) => ({ ...s, hosts: s.hosts.map((h) => (h.id === id ? { ...h, name } : h)) }))
  }

  async function handleDeleteHost(id: string) {
    await mutateAdmin(() => deleteHost(id), (s) => ({ ...s, hosts: s.hosts.filter((h) => h.id !== id) }))
  }

  async function handleConsoleInput(command: string) {
    if (!selectedInstance || !command.trim()) return
    try {
      await consoleInput(selectedInstance.id, command)
    } catch {
      /* local-preview mode has no backend to send to */
    }
  }

  async function handleSaveConfig() {
    if (!selectedInstance) return
    setBusyAction('config')
    try {
      const updated = await patchInstanceConfig(selectedInstance.id, configDraft)
      setSnapshot((current) => ({ ...current, instances: current.instances.map((item) => (item.id === updated.id ? updated : item)) }))
    } catch {
      // local-preview mode: persist the draft into the snapshot directly.
      setSnapshot((current) => ({
        ...current,
        instances: current.instances.map((item) => (item.id === selectedInstance.id ? { ...item, configSnapshot: { ...configDraft } } : item))
      }))
    } finally {
      setBusyAction(null)
    }
  }

  async function handleApproveUpdate(id: string, runNow: boolean) {
    try {
      await approveUpdate(id, runNow)
      if (source === 'api') {
        await loadDashboard()
        if (runNow) setView('jobs')
        return
      }
    } catch {
      /* fall through to local update */
    }
    setSnapshot((current) => ({
      ...current,
      updates: current.updates.map((item) => (item.id === id ? { ...item, status: 'approved', approvedAt: new Date().toISOString() } : item))
    }))
  }

  async function handleDeferUpdate(id: string) {
    const deferredTo = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString()
    try {
      await deferUpdate(id, deferredTo)
      if (source === 'api') {
        await loadDashboard()
        return
      }
    } catch {
      /* fall through to local update */
    }
    setSnapshot((current) => ({
      ...current,
      updates: current.updates.map((item) => (item.id === id ? { ...item, status: 'deferred', deferredTo } : item))
    }))
  }

  async function handleWizardComplete(result: { host?: Host; instance?: Instance; jobs: Job[] }) {
    if (source === 'api') {
      await loadDashboard()
      if (result.instance) {
        setSelectedInstanceId(result.instance.id)
        setView('instance')
      }
      return
    }
    setSnapshot((current) => ({
      ...current,
      hosts: result.host ? [...current.hosts, result.host] : current.hosts,
      instances: result.instance ? [...current.instances, result.instance] : current.instances,
      jobs: [...result.jobs, ...current.jobs]
    }))
    if (result.instance) {
      setSelectedInstanceId(result.instance.id)
      setView('instance')
    }
  }

  const tabs: Array<{ id: View; label: string; icon: typeof Server; count?: number }> = [
    { id: 'fleet', label: 'Fleet', icon: Server, count: snapshot.hosts.length },
    { id: 'instance', label: 'Instance', icon: TerminalSquare, count: snapshot.instances.length },
    { id: 'files', label: 'Files', icon: FolderTree },
    { id: 'updates', label: 'Updates', icon: Upload, count: snapshot.updates.length },
    { id: 'jobs', label: 'Jobs', icon: History, count: snapshot.jobs.filter((job) => job.status === 'running' || job.status === 'queued').length },
    { id: 'admin', label: 'Admin', icon: UserCog }
  ]

  if (authRequired) {
    return <AuthView mode={authMode} setMode={setAuthMode} error={authError} onSubmit={handleAuth} />
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand-block">
          <Database size={24} />
          <div>
            <strong>LGSM Fleet</strong>
            <span>{source === 'api' ? 'API online' : 'local preview'}</span>
          </div>
        </div>
        <nav className="nav-list" aria-label="Primary">
          {tabs.map((tab) => {
            const Icon = tab.icon
            return (
              <button key={tab.id} className={tab.id === view ? 'active' : ''} onClick={() => setView(tab.id)}>
                <Icon size={18} />
                <span>{tab.label}</span>
                {typeof tab.count === 'number' ? <em>{tab.count}</em> : null}
              </button>
            )
          })}
        </nav>
        <div className="guardrail">
          <Shield size={17} />
          <span>LGSM command allowlist</span>
        </div>
        <button className="secondary sign-out" onClick={handleLogout}>
          <LockKeyhole size={16} />
          <span>Sign out</span>
        </button>
      </aside>

      <main className="workspace">
        <header className="topbar">
          <div>
            <h1>{selectedInstance ? selectedInstance.name : 'Fleet'}</h1>
            <p>{selectedHost ? `${selectedHost.name} · ${selectedInstance.scriptName} · ${selectedInstance.installPath}` : 'No instance selected'}</p>
          </div>
          <div className="topbar-actions">
            <label className="search-box">
              <Search size={18} />
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search fleet" />
            </label>
            <button className="secondary" onClick={() => setImportOpen(true)}>
              <Search size={16} />
              <span>Import existing</span>
            </button>
            <button className="primary-action" onClick={() => setWizardOpen(true)}>
              <Plus size={17} />
              <span>Add Server</span>
            </button>
          </div>
        </header>

        <section className="metric-row">
          <Metric label="Hosts" value={snapshot.hosts.length} sub={`${snapshot.hosts.filter((host) => host.health === 'healthy').length} healthy`} tone="ok" />
          <Metric label="Instances" value={snapshot.instances.length} sub={`${snapshot.instances.filter((instance) => instance.status === 'online').length} online`} tone="ok" />
          <Metric label="Players" value={snapshot.instances.reduce((sum, instance) => sum + instance.players.online, 0)} sub={`${snapshot.instances.reduce((sum, instance) => sum + instance.players.max, 0)} capacity`} tone="neutral" />
          <Metric label="Jobs" value={snapshot.jobs.filter((job) => job.status === 'running' || job.status === 'queued').length} sub="active queue" tone="warn" />
          <Metric label="Alerts" value={snapshot.notifications.filter((item) => !item.read).length} sub="unread" tone="danger" />
        </section>

        {view === 'fleet' ? (
          <FleetView
            snapshot={snapshot}
            instances={instances}
            selectedInstanceId={selectedInstance?.id ?? ''}
            onSelectInstance={(id) => {
              setSelectedInstanceId(id)
              setView('instance')
            }}
            onTestHost={handleTestHost}
            onRenameHost={handleRenameHost}
            onDeleteHost={handleDeleteHost}
          />
        ) : null}

        {view === 'instance' && selectedInstance ? (
          <InstanceView
            instance={selectedInstance}
            host={selectedHost}
            snapshot={snapshot}
            configDraft={configDraft}
            setConfigDraft={setConfigDraft}
            busyAction={busyAction}
            onAction={handleAction}
            onSaveConfig={handleSaveConfig}
            onConsoleInput={handleConsoleInput}
            live={source === 'api'}
          />
        ) : null}

        {view === 'files' && selectedInstance ? <FilesView instance={selectedInstance} live={source === 'api'} /> : null}
        {view === 'updates' ? <UpdatesView snapshot={snapshot} onApprove={handleApproveUpdate} onDefer={handleDeferUpdate} /> : null}
        {view === 'jobs' ? <JobsView snapshot={snapshot} selectedJob={selectedJob} setSelectedJobId={setSelectedJobId} onCancelJob={handleCancelJob} live={source === 'api'} /> : null}
        {view === 'admin' ? (
          <AdminView
            snapshot={snapshot}
            onCreateUser={handleCreateUser}
            onUpdateUser={handleUpdateUser}
            onDeleteUser={handleDeleteUser}
            onCreateChannel={handleCreateChannel}
            onUpdateChannel={handleUpdateChannel}
            onDeleteChannel={handleDeleteChannel}
            onCreateSchedule={handleCreateSchedule}
            onToggleSchedule={handleToggleSchedule}
            onDeleteSchedule={handleDeleteSchedule}
          />
        ) : null}
      </main>
      {wizardOpen ? (
        <AddServerWizard
          snapshot={snapshot}
          source={source}
          onClose={() => setWizardOpen(false)}
          onComplete={handleWizardComplete}
        />
      ) : null}
      {importOpen ? (
        <ImportWizard
          snapshot={snapshot}
          onClose={() => setImportOpen(false)}
          onComplete={async () => {
            if (source === 'api') await loadDashboard()
          }}
        />
      ) : null}
    </div>
  )
}

// pollJobLogs waits for a job to reach a terminal state and returns its log
// lines (used to read scan-lgsm output).
async function pollJobLogs(jobId: string): Promise<string[]> {
  for (let attempt = 0; attempt < 30; attempt += 1) {
    const job = await getJob(jobId)
    if (job.status === 'succeeded' || job.status === 'failed' || job.status === 'canceled') {
      return (job.logs ?? []).map((line) => line.line)
    }
    await new Promise((resolve) => setTimeout(resolve, 1000))
  }
  const job = await getJob(jobId)
  return (job.logs ?? []).map((line) => line.line)
}

function ImportWizard({
  snapshot,
  onClose,
  onComplete
}: {
  snapshot: DashboardSnapshot
  onClose: () => void
  onComplete: () => Promise<void>
}) {
  const [hostId, setHostId] = useState(snapshot.hosts[0]?.id ?? '')
  const [scanning, setScanning] = useState(false)
  const [candidates, setCandidates] = useState<ImportCandidate[]>([])
  const [error, setError] = useState('')
  const [imported, setImported] = useState<string[]>([])

  async function scan() {
    if (!hostId) return
    setScanning(true)
    setError('')
    setCandidates([])
    setImported([])
    try {
      const job = await scanHost(hostId)
      const lines = await pollJobLogs(job.id)
      const found = parseScanOutput(lines).map((path) => deriveImportCandidate(path, snapshot.games))
      setCandidates(found)
      if (found.length === 0) {
        setError('No LinuxGSM servers found in the scanned paths.')
      }
    } catch (err) {
      setError(`Scan failed: ${err instanceof Error ? err.message : String(err)} (import requires the API connected to a real host).`)
    } finally {
      setScanning(false)
    }
  }

  async function importOne(candidate: ImportCandidate) {
    setError('')
    try {
      await createInstance({
        hostId,
        name: `${candidate.gameName} (${candidate.linuxUser})`,
        gameId: candidate.gameId || snapshot.games[0]?.id || '',
        linuxUser: candidate.linuxUser,
        installPath: candidate.installPath,
        scriptName: candidate.scriptName,
        configPath: instanceConfigPath(candidate.installPath, candidate.scriptName),
        status: 'unknown',
        configSnapshot: {}
      })
      setImported((current) => [...current, candidate.path])
      await onComplete()
    } catch (err) {
      setError(`Import failed: ${err instanceof Error ? err.message : String(err)}`)
    }
  }

  function setGame(path: string, gameId: string) {
    setCandidates((current) =>
      current.map((candidate) => {
        if (candidate.path !== path) return candidate
        const game = snapshot.games.find((item) => item.id === gameId)
        return { ...candidate, gameId, gameName: game?.name ?? candidate.gameName }
      })
    )
  }

  return (
    <div className="modal-backdrop" role="presentation">
      <section className="wizard-panel" role="dialog" aria-modal="true" aria-label="Import existing servers">
        <header className="wizard-head">
          <div>
            <h2>Import Existing Servers</h2>
            <p>Scan a host for installed LinuxGSM servers and adopt them without reinstalling.</p>
          </div>
          <button className="icon-button" onClick={onClose} aria-label="Close">x</button>
        </header>
        <div className="wizard-grid">
          <label>
            <span>Host</span>
            <select value={hostId} onChange={(event) => setHostId(event.target.value)}>
              {snapshot.hosts.map((host) => (
                <option key={host.id} value={host.id}>{host.name} ({host.address})</option>
              ))}
            </select>
          </label>
          <button disabled={scanning || !hostId} onClick={scan}>{scanning ? 'Scanning…' : 'Scan host'}</button>
        </div>
        {error ? <div className="auth-error"><AlertTriangle size={16} />{error}</div> : null}
        {candidates.length > 0 ? (
          <table className="data-table">
            <thead>
              <tr><th>Path</th><th>Game</th><th></th></tr>
            </thead>
            <tbody>
              {candidates.map((candidate) => (
                <tr key={candidate.path}>
                  <td>{candidate.path}</td>
                  <td>
                    <select value={candidate.gameId} onChange={(event) => setGame(candidate.path, event.target.value)}>
                      <option value="">(select game)</option>
                      {snapshot.games.map((game) => (
                        <option key={game.id} value={game.id}>{game.name}</option>
                      ))}
                    </select>
                  </td>
                  <td className="row-actions">
                    {imported.includes(candidate.path) ? (
                      <span className="hint">imported ✓</span>
                    ) : (
                      <button disabled={!candidate.gameId} onClick={() => importOne(candidate)}>Import</button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
        <footer className="wizard-footer">
          <button className="secondary" onClick={onClose}>Done</button>
        </footer>
      </section>
    </div>
  )
}

function AddServerWizard({
  snapshot,
  source,
  onClose,
  onComplete
}: {
  snapshot: DashboardSnapshot
  source: 'api' | 'local'
  onClose: () => void
  onComplete: (result: { host?: Host; instance?: Instance; jobs: Job[] }) => Promise<void>
}) {
  const firstGame = snapshot.games[0]
  const [step, setStep] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [form, setForm] = useState({
    hostName: 'edge-new-01',
    address: '192.0.2.25',
    sshPort: '22',
    username: 'lgsm-provisioner',
    credentialRef: 'agent',
    region: 'local',
    gameId: firstGame?.id ?? 'cs2',
    instanceName: firstGame ? `${firstGame.name} New` : 'New Server',
    linuxUser: firstGame?.scriptName ?? 'gameserver',
    installPath: firstGame ? `/home/${firstGame.scriptName}` : '/home/gameserver',
    scriptName: firstGame?.scriptName ?? 'gameserver',
    port: String(firstGame?.defaultPort ?? 27015),
    maintenanceWindow: 'Sun 03:00-05:00',
    autoInstall: true
  })

  const selectedGame = snapshot.games.find((game) => game.id === form.gameId) ?? firstGame
  const steps = ['Host', 'Game', 'Install']

  function update(next: Partial<typeof form>) {
    setForm((current) => ({ ...current, ...next }))
  }

  function applyGame(gameId: string) {
    const game = snapshot.games.find((item) => item.id === gameId)
    const defaults = deriveGameDefaults(game, {
      instanceName: form.instanceName,
      linuxUser: form.linuxUser,
      installPath: form.installPath,
      scriptName: form.scriptName,
      port: form.port
    })
    update({ gameId, ...defaults })
  }

  async function submit() {
    setBusy(true)
    setError('')
    try {
      const now = new Date().toISOString()
      if (source === 'api') {
        const host = await createHost({
          name: form.hostName,
          address: form.address,
          sshPort: Number(form.sshPort),
          username: form.username,
          accessMode: 'sudo-provisioner',
          credentialRef: form.credentialRef,
          labels: { region: form.region, tier: 'production' },
          health: 'unknown'
        })
        const testJob = await testHost(host.id)
        const instance = await createInstance({
          hostId: host.id,
          name: form.instanceName,
          gameId: form.gameId,
          linuxUser: form.linuxUser,
          installPath: form.installPath,
          scriptName: form.scriptName,
          configPath: instanceConfigPath(form.installPath, form.scriptName),
          status: 'unknown',
          ports: [{ name: 'game', protocol: 'udp', number: Number(form.port) }],
          maintenance: { mode: 'window', window: form.maintenanceWindow, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, autoApply: false },
          configSnapshot: {}
        })
        const installJob = form.autoInstall ? await runInstanceAction(instance.id, 'auto-install', true) : undefined
        await onComplete({ host, instance, jobs: [testJob, installJob].filter(Boolean) as Job[] })
      } else {
        const host: Host = {
          id: `host-local-${Date.now()}`,
          name: form.hostName,
          address: form.address,
          sshPort: Number(form.sshPort),
          username: form.username,
          accessMode: 'sudo-provisioner',
          credentialRef: form.credentialRef,
          labels: { region: form.region, tier: 'production' },
          health: 'unknown',
          diskFreeGb: 0,
          cpuPercent: 0,
          memoryPercent: 0,
          createdAt: now,
          updatedAt: now
        }
        const instance: Instance = {
          id: `inst-local-${Date.now()}`,
          hostId: host.id,
          name: form.instanceName,
          gameId: form.gameId,
          linuxUser: form.linuxUser,
          installPath: form.installPath,
          scriptName: form.scriptName,
          configPath: instanceConfigPath(form.installPath, form.scriptName),
          status: 'unknown',
          ports: [{ name: 'game', protocol: 'udp', number: Number(form.port) }],
          allowedRoots: defaultAllowedRoots(form.installPath, form.scriptName),
          players: { online: 0, max: 0 },
          maintenance: { mode: 'window', window: form.maintenanceWindow, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, autoApply: false },
          configSnapshot: {},
          createdAt: now,
          updatedAt: now
        }
        const jobs = form.autoInstall ? [localJob(instance, 'auto-install', true)] : []
        await onComplete({ host, instance, jobs })
      }
      onClose()
    } catch (error) {
      setError(error instanceof Error ? error.message : 'Unable to add server')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="modal-backdrop" role="presentation">
      <section className="wizard-panel" role="dialog" aria-modal="true" aria-label="Add game server">
        <header className="wizard-head">
          <div>
            <h2>Add Game Server</h2>
            <p>{source === 'api' ? 'Creates host, tests SSH, creates instance, and queues LGSM install.' : 'Local preview mode creates a simulated server entry.'}</p>
          </div>
          <button className="icon-button" onClick={onClose} aria-label="Close wizard">x</button>
        </header>
        <div className="wizard-steps">
          {steps.map((label, index) => (
            <button key={label} className={index === step ? 'active' : ''} onClick={() => setStep(index)}>
              <span>{index + 1}</span>
              {label}
            </button>
          ))}
        </div>
        {step === 0 ? (
          <div className="wizard-grid">
            <label><span>Host name</span><input value={form.hostName} onChange={(event) => update({ hostName: event.target.value })} /></label>
            <label><span>Address</span><input value={form.address} onChange={(event) => update({ address: event.target.value })} /></label>
            <label><span>SSH port</span><input value={form.sshPort} onChange={(event) => update({ sshPort: event.target.value })} /></label>
            <label><span>Provisioner user</span><input value={form.username} onChange={(event) => update({ username: event.target.value })} /></label>
            <label className="wide"><span>Credential ref</span><input value={form.credentialRef} onChange={(event) => update({ credentialRef: event.target.value })} /></label>
            <label><span>Region label</span><input value={form.region} onChange={(event) => update({ region: event.target.value })} /></label>
          </div>
        ) : null}
        {step === 1 ? (
          <div className="game-picker">
            {snapshot.games.map((game) => (
              <button key={game.id} className={game.id === form.gameId ? 'game-option active' : 'game-option'} onClick={() => applyGame(game.id)}>
                <strong>{game.name}</strong>
                <span>{game.scriptName} · {game.defaultPort}/udp</span>
              </button>
            ))}
          </div>
        ) : null}
        {step === 2 ? (
          <div className="wizard-grid">
            <label><span>Instance name</span><input value={form.instanceName} onChange={(event) => update({ instanceName: event.target.value })} /></label>
            <label><span>Linux user</span><input value={form.linuxUser} onChange={(event) => update({ linuxUser: event.target.value })} /></label>
            <label><span>Script name</span><input value={form.scriptName} onChange={(event) => update({ scriptName: event.target.value })} /></label>
            <label><span>Game port</span><input value={form.port} onChange={(event) => update({ port: event.target.value })} /></label>
            <label className="wide"><span>Install path</span><input value={form.installPath} onChange={(event) => update({ installPath: event.target.value })} /></label>
            <label className="wide"><span>Maintenance window</span><input value={form.maintenanceWindow} onChange={(event) => update({ maintenanceWindow: event.target.value })} /></label>
            <label className="checkbox-row wide"><input type="checkbox" checked={form.autoInstall} onChange={(event) => update({ autoInstall: event.target.checked })} /><span>Queue LGSM auto-install after creation</span></label>
          </div>
        ) : null}
        <div className="wizard-summary">
          <Detail label="Game" value={selectedGame?.name ?? form.gameId} />
          <Detail label="Target" value={`${form.username}@${form.address}:${form.sshPort}`} />
          <Detail label="Script" value={form.scriptName} />
        </div>
        {error ? <div className="auth-error"><AlertTriangle size={16} />{error}</div> : null}
        <footer className="wizard-footer">
          <button className="secondary" onClick={onClose}>Cancel</button>
          <button className="secondary" disabled={step === 0} onClick={() => setStep((current) => Math.max(0, current - 1))}>Back</button>
          {step < steps.length - 1 ? (
            <button onClick={() => setStep((current) => Math.min(steps.length - 1, current + 1))}>Next</button>
          ) : (
            <button disabled={busy} onClick={submit}>{busy ? 'Creating' : 'Create Server'}</button>
          )}
        </footer>
      </section>
    </div>
  )
}

function AuthView({
  mode,
  setMode,
  error,
  onSubmit
}: {
  mode: 'login' | 'setup'
  setMode: (mode: 'login' | 'setup') => void
  error: string
  onSubmit: (values: { name: string; email: string; password: string }) => void
}) {
  const [name, setName] = useState('Administrator')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  return (
    <main className="auth-shell">
      <section className="auth-panel">
        <div className="brand-block auth-brand">
          <Database size={24} />
          <div>
            <strong>LGSM Fleet</strong>
            <span>{mode === 'setup' ? 'first administrator' : 'operator access'}</span>
          </div>
        </div>
        <div className="auth-tabs">
          <button className={mode === 'login' ? 'active' : ''} onClick={() => setMode('login')}>Login</button>
          <button className={mode === 'setup' ? 'active' : ''} onClick={() => setMode('setup')}>Setup</button>
        </div>
        <form
          className="auth-form"
          onSubmit={(event) => {
            event.preventDefault()
            onSubmit({ name, email, password })
          }}
        >
          {mode === 'setup' ? <input value={name} onChange={(event) => setName(event.target.value)} placeholder="Name" /> : null}
          <input value={email} onChange={(event) => setEmail(event.target.value)} placeholder="Email" type="email" />
          <input value={password} onChange={(event) => setPassword(event.target.value)} placeholder="Password" type="password" />
          {error ? <div className="auth-error"><AlertTriangle size={16} />{error}</div> : null}
          <button>{mode === 'setup' ? 'Create Admin' : 'Login'}</button>
        </form>
      </section>
    </main>
  )
}

function FleetView({
  snapshot,
  instances,
  selectedInstanceId,
  onSelectInstance,
  onTestHost,
  onRenameHost,
  onDeleteHost
}: {
  snapshot: DashboardSnapshot
  instances: Instance[]
  selectedInstanceId: string
  onSelectInstance: (id: string) => void
  onTestHost: (id: string) => void
  onRenameHost: (id: string, name: string) => void
  onDeleteHost: (id: string) => void
}) {
  return (
    <div className="fleet-grid">
      <section className="panel host-panel">
        <PanelTitle icon={Server} title="Hosts" right={`${snapshot.hosts.length} connected`} />
        <div className="host-list">
          {snapshot.hosts.map((host) => (
            <HostRow
              key={host.id}
              host={host}
              instances={snapshot.instances.filter((instance) => instance.hostId === host.id)}
              onTest={onTestHost}
              onRename={onRenameHost}
              onDelete={onDeleteHost}
            />
          ))}
        </div>
      </section>
      <section className="panel table-panel">
        <PanelTitle icon={TerminalSquare} title="Instances" right={`${instances.length} shown`} />
        <InstanceTable snapshot={snapshot} instances={instances} selectedInstanceId={selectedInstanceId} onSelect={onSelectInstance} />
      </section>
    </div>
  )
}

function InstanceView({
  instance,
  host,
  snapshot,
  configDraft,
  setConfigDraft,
  busyAction,
  onAction,
  onSaveConfig,
  onConsoleInput,
  live
}: {
  instance: Instance
  host?: Host
  snapshot: DashboardSnapshot
  configDraft: Record<string, string>
  setConfigDraft: (value: Record<string, string>) => void
  busyAction: string | null
  onAction: (action: string, confirmed?: boolean) => void
  onSaveConfig: () => void
  onConsoleInput: (command: string) => void
  live: boolean
}) {
  const game = snapshot.games.find((item) => item.id === instance.gameId)
  return (
    <div className="instance-grid">
      <section className="panel command-panel">
        <PanelTitle icon={Wrench} title="Actions" right={game?.name ?? instance.gameId} />
        <div className="action-strip">
          <ActionButton icon={Play} label="Start" busy={busyAction === 'start'} onClick={() => onAction('start')} />
          <ActionButton icon={Square} label="Stop" tone="danger" busy={busyAction === 'stop'} onClick={() => onAction('stop', true)} />
          <ActionButton icon={RotateCw} label="Restart" tone="warn" busy={busyAction === 'restart'} onClick={() => onAction('restart', true)} />
          <ActionButton icon={Upload} label="Update" busy={busyAction === 'update'} onClick={() => onAction('update')} />
          <ActionButton icon={CheckCircle2} label="Monitor" busy={busyAction === 'monitor'} onClick={() => onAction('monitor')} />
        </div>
        <div className="instance-summary">
          <Detail label="Host" value={host ? `${host.name} (${host.address})` : instance.hostId} />
          <Detail label="User" value={instance.linuxUser} />
          <Detail label="Script" value={instance.scriptName} />
          <Detail label="Config" value={instance.configPath} />
          <Detail label="Maintenance" value={`${instance.maintenance.window} · ${instance.maintenance.timezone}`} />
        </div>
      </section>
      <section className="panel config-panel">
        <PanelTitle icon={LockKeyhole} title="Config Snapshot" right="common + instance" />
        <div className="config-editor">
          {Object.entries(configDraft).map(([key, value]) => (
            <label key={key} className="config-row">
              <span>{key}</span>
              <input value={value} onChange={(event) => setConfigDraft({ ...configDraft, [key]: event.target.value })} />
            </label>
          ))}
        </div>
        <div className="panel-footer">
          <button disabled={busyAction === 'config'} onClick={onSaveConfig}>{busyAction === 'config' ? 'Saving…' : 'Save Config'}</button>
        </div>
      </section>
      <ConsolePanel instance={instance} live={live} onConsoleInput={onConsoleInput} />
    </div>
  )
}

function ConsolePanel({ instance, live, onConsoleInput }: { instance: Instance; live: boolean; onConsoleInput: (command: string) => void }) {
  const [lines, setLines] = useState<StreamLine[]>([])
  const [command, setCommand] = useState('')

  useEffect(() => {
    setLines([])
    if (!live) return
    return streamConsole(instance.id, (line) => setLines((current) => [...current.slice(-400), line]))
  }, [live, instance.id])

  function send() {
    const value = command.trim()
    if (!value) return
    onConsoleInput(value)
    setLines((current) => [...current, { at: new Date().toISOString(), stream: 'stdin', line: value }])
    setCommand('')
  }

  const body = lines.length
    ? lines.map((line) => `[${line.stream}] ${line.line}`).join('\n')
    : `tmux: ${instance.scriptName}\nstatus: ${instance.status}\nplayers: ${instance.players.online}/${instance.players.max}\n${live ? 'waiting for console output…' : 'connect to the API for the live console'}`

  return (
    <section className="panel console-panel">
      <PanelTitle icon={TerminalSquare} title="Console" right={instance.status} />
      <pre className="console-lines">{body}</pre>
      <div className="console-input">
        <input
          value={command}
          placeholder="say Server maintenance in 10 minutes"
          onChange={(event) => setCommand(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') send()
          }}
        />
        <button onClick={send}>Send</button>
      </div>
    </section>
  )
}

function FilesView({ instance, live }: { instance: Instance; live: boolean }) {
  const roots = instance.allowedRoots
  const [rootName, setRootName] = useState(roots[0]?.name ?? '')
  const [relPath, setRelPath] = useState('.')
  const [entries, setEntries] = useState<FileEntry[]>([])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [refreshTick, setRefreshTick] = useState(0)
  const [openPath, setOpenPath] = useState<string | null>(null)
  const [content, setContent] = useState('')

  const selectedRoot = roots.find((root) => root.name === rootName)
  const readOnly = selectedRoot?.readOnly ?? true

  useEffect(() => {
    if (!live || !rootName) {
      setEntries([])
      return
    }
    let cancelled = false
    setError('')
    listFiles(instance.id, relPath, rootName)
      .then((items) => {
        if (!cancelled) setEntries(items)
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err))
      })
    return () => {
      cancelled = true
    }
  }, [live, instance.id, rootName, relPath, refreshTick])

  const refresh = () => setRefreshTick((tick) => tick + 1)

  async function run(label: string, fn: () => Promise<unknown>, afterRefresh = true) {
    setBusy(true)
    setError('')
    try {
      await fn()
      if (afterRefresh) refresh()
    } catch (err) {
      setError(`${label}: ${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setBusy(false)
    }
  }

  async function openFile(name: string) {
    const path = joinRel(relPath, name)
    await run(
      'open',
      async () => {
        const file = await readFile(instance.id, path, rootName)
        setOpenPath(path)
        setContent(file.content)
      },
      false
    )
  }

  function newFile() {
    const name = window.prompt('New file name (relative to current directory)')
    if (!name) return
    setOpenPath(joinRel(relPath, name))
    setContent('')
  }

  return (
    <div className="files-grid">
      <section className="panel roots-panel">
        <PanelTitle icon={FolderTree} title="Allowed Roots" right={`${roots.length} roots`} />
        <div className="root-list">
          {roots.map((root) => (
            <button
              className={`root-row${root.name === rootName ? ' active' : ''}`}
              key={root.path}
              onClick={() => {
                setRootName(root.name)
                setRelPath('.')
                setOpenPath(null)
              }}
            >
              <div>
                <strong>{root.name}</strong>
                <span>{root.path}</span>
              </div>
              <StatusPill value={root.readOnly ? 'read-only' : 'writable'} tone={root.readOnly ? 'neutral' : 'ok'} />
            </button>
          ))}
        </div>
      </section>

      <section className="panel file-table-panel">
        <PanelTitle icon={Database} title={`${rootName || 'files'} / ${relPath}`} right={instance.linuxUser} />
        {!live ? (
          <p className="hint">Connect to the API to browse files live.</p>
        ) : (
          <>
            <div className="panel-footer">
              <button className="secondary" disabled={relPath === '.'} onClick={() => setRelPath(parentRel(relPath))}>Up</button>
              <button className="secondary" onClick={refresh}>Refresh</button>
              <button disabled={readOnly || busy} onClick={newFile}>New file</button>
            </div>
            {error ? <div className="auth-error"><AlertTriangle size={16} />{error}</div> : null}
            <table className="data-table">
              <thead>
                <tr><th>Name</th><th>Mode</th><th>Size</th><th></th></tr>
              </thead>
              <tbody>
                {entries.map((entry) => (
                  <tr key={entry.path}>
                    <td>{entry.type === 'directory' ? '📁 ' : ''}{entry.name}</td>
                    <td>{entry.mode}</td>
                    <td>{entry.type === 'directory' ? '—' : `${entry.size}`}</td>
                    <td className="row-actions">
                      {entry.type === 'directory' ? (
                        <>
                          <button className="secondary" onClick={() => { setRelPath(joinRel(relPath, entry.name)); setOpenPath(null) }}>Open</button>
                          <button className="secondary" disabled={readOnly || busy} onClick={() => run('archive', () => archivePath(instance.id, joinRel(relPath, entry.name)))}>Archive</button>
                        </>
                      ) : (
                        <>
                          <button className="secondary" disabled={busy} onClick={() => openFile(entry.name)}>Open</button>
                          {isArchive(entry.name) ? (
                            <button className="secondary" disabled={readOnly || busy} onClick={() => run('extract', () => extractArchive(instance.id, joinRel(relPath, entry.name)))}>Extract</button>
                          ) : null}
                          <button className="secondary danger" disabled={readOnly || busy} onClick={() => run('delete', () => deleteFile(instance.id, joinRel(relPath, entry.name), rootName))}>Delete</button>
                        </>
                      )}
                    </td>
                  </tr>
                ))}
                {entries.length === 0 ? <tr><td colSpan={4} className="hint">empty</td></tr> : null}
              </tbody>
            </table>
          </>
        )}
      </section>

      {openPath != null ? (
        <section className="panel file-editor-panel">
          <PanelTitle icon={LockKeyhole} title={`Edit ${openPath}`} right={readOnly ? 'read-only root' : 'writable'} />
          <textarea className="file-editor" value={content} onChange={(event) => setContent(event.target.value)} rows={16} />
          <div className="panel-footer">
            <button className="secondary" onClick={() => setOpenPath(null)}>Close</button>
            <button
              disabled={readOnly || busy}
              onClick={() =>
                run('save', async () => {
                  await uploadFile(instance.id, openPath, content)
                  setOpenPath(null)
                })
              }
            >
              {busy ? 'Saving…' : 'Save'}
            </button>
          </div>
        </section>
      ) : null}
    </div>
  )
}

function UpdatesView({
  snapshot,
  onApprove,
  onDefer
}: {
  snapshot: DashboardSnapshot
  onApprove: (id: string, runNow: boolean) => void
  onDefer: (id: string) => void
}) {
  return (
    <div className="split-grid">
      <section className="panel">
        <PanelTitle icon={Upload} title="Update Center" right="maintenance windows" />
        <table className="data-table">
          <thead>
            <tr>
              <th>Instance</th>
              <th>Status</th>
              <th>Version</th>
              <th>Detected</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {snapshot.updates.map((update) => {
              const instance = snapshot.instances.find((item) => item.id === update.instanceId)
              return (
                <tr key={update.id}>
                  <td>{instance?.name ?? update.instanceId}</td>
                  <td><StatusPill value={update.status} /></td>
                  <td>{update.gameVersion ?? update.lgsmVersion ?? 'pending'}</td>
                  <td>{relative(update.detectedAt)}</td>
                  <td className="row-actions">
                    <button disabled={update.status === 'approved'} onClick={() => onApprove(update.id, false)}>Approve</button>
                    <button className="secondary" onClick={() => onApprove(update.id, true)}>Approve &amp; run</button>
                    <button className="secondary" onClick={() => onDefer(update.id)}>Defer</button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </section>
      <section className="panel">
        <PanelTitle icon={CalendarClock} title="Schedules" right={`${snapshot.schedules.filter((item) => item.enabled).length} enabled`} />
        <div className="schedule-list">
          {snapshot.schedules.map((schedule) => (
            <div className="schedule-row" key={schedule.id}>
              <strong>{schedule.name}</strong>
              <span>{schedule.action}</span>
              <code>{schedule.cron}</code>
              <StatusPill value={schedule.enabled ? 'enabled' : 'disabled'} tone={schedule.enabled ? 'ok' : 'neutral'} />
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

function JobsView({
  snapshot,
  selectedJob,
  setSelectedJobId,
  onCancelJob,
  live
}: {
  snapshot: DashboardSnapshot
  selectedJob?: Job
  setSelectedJobId: (id: string) => void
  onCancelJob: (id: string) => void
  live: boolean
}) {
  const cancelable = selectedJob && (selectedJob.status === 'running' || selectedJob.status === 'queued')
  const [liveLines, setLiveLines] = useState<StreamLine[]>([])

  useEffect(() => {
    setLiveLines([])
    if (!live || !selectedJob || (selectedJob.status !== 'running' && selectedJob.status !== 'queued')) {
      return
    }
    return streamJobLogs(selectedJob.id, (line) => setLiveLines((current) => [...current, line]))
  }, [live, selectedJob?.id])

  const storedLines = selectedJob?.logs ?? []
  const shownLines = liveLines.length ? liveLines : storedLines
  const lines = shownLines.length ? shownLines : [{ at: new Date().toISOString(), stream: 'stdout', line: 'no log lines' }]
  return (
    <div className="jobs-grid">
      <section className="panel">
        <PanelTitle icon={History} title="Job History" right={`${snapshot.jobs.length} jobs`} />
        <div className="job-list">
          {snapshot.jobs.map((job) => (
            <button className={job.id === selectedJob?.id ? 'job-row active' : 'job-row'} key={job.id} onClick={() => setSelectedJobId(job.id)}>
              <span>{job.type}</span>
              <StatusPill value={job.status} />
              <small>{relative(job.createdAt)}</small>
            </button>
          ))}
        </div>
      </section>
      <section className="panel">
        <PanelTitle
          icon={TerminalSquare}
          title="Job Log"
          right={selectedJob?.command ?? ''}
        />
        {cancelable && selectedJob ? (
          <div className="job-actions">
            <button className="secondary danger" onClick={() => onCancelJob(selectedJob.id)}>
              <Square size={14} /> Cancel job
            </button>
          </div>
        ) : null}
        <pre className="console-lines tall">
          {lines.map((line) => `[${line.stream}] ${line.line}`).join('\n')}
        </pre>
      </section>
    </div>
  )
}

function AdminView({
  snapshot,
  onCreateUser,
  onUpdateUser,
  onDeleteUser,
  onCreateChannel,
  onUpdateChannel,
  onDeleteChannel,
  onCreateSchedule,
  onToggleSchedule,
  onDeleteSchedule
}: {
  snapshot: DashboardSnapshot
  onCreateUser: (values: { name: string; email: string; role: Role; password: string }) => void
  onUpdateUser: (id: string, patch: Partial<User>) => void
  onDeleteUser: (id: string) => void
  onCreateChannel: (values: Partial<NotificationChannel>) => void
  onUpdateChannel: (id: string, patch: Partial<NotificationChannel>) => void
  onDeleteChannel: (id: string) => void
  onCreateSchedule: (values: Partial<Schedule>) => void
  onToggleSchedule: (schedule: Schedule) => void
  onDeleteSchedule: (id: string) => void
}) {
  return (
    <div className="admin-grid">
      <UsersPanel users={snapshot.users} onCreate={onCreateUser} onUpdate={onUpdateUser} onDelete={onDeleteUser} />
      <ChannelsPanel channels={snapshot.notificationChannels} onCreate={onCreateChannel} onUpdate={onUpdateChannel} onDelete={onDeleteChannel} />
      <SchedulesPanel schedules={snapshot.schedules} instances={snapshot.instances} onCreate={onCreateSchedule} onToggle={onToggleSchedule} onDelete={onDeleteSchedule} />
      <section className="panel audit-panel">
        <PanelTitle icon={Shield} title="Audit" right={`${snapshot.audit.length} events`} />
        <table className="data-table">
          <tbody>
            {snapshot.audit.map((event) => (
              <tr key={event.id}>
                <td>{event.action}</td>
                <td>{event.targetType}</td>
                <td>{event.targetId ?? '-'}</td>
                <td>{relative(event.createdAt)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  )
}

function UsersPanel({
  users,
  onCreate,
  onUpdate,
  onDelete
}: {
  users: User[]
  onCreate: (values: { name: string; email: string; role: Role; password: string }) => void
  onUpdate: (id: string, patch: Partial<User>) => void
  onDelete: (id: string) => void
}) {
  const [form, setForm] = useState<{ name: string; email: string; role: Role; password: string }>({ name: '', email: '', role: 'viewer', password: '' })
  return (
    <section className="panel">
      <PanelTitle icon={UserCog} title="Users" right={`${users.length} accounts`} />
      <table className="data-table">
        <tbody>
          {users.map((user) => (
            <tr key={user.id}>
              <td>{user.name}</td>
              <td>{user.email}</td>
              <td>
                <select value={user.role} onChange={(event) => onUpdate(user.id, { role: event.target.value as Role })}>
                  <option value="admin">admin</option>
                  <option value="operator">operator</option>
                  <option value="viewer">viewer</option>
                </select>
              </td>
              <td className="row-actions"><button className="secondary danger" onClick={() => onDelete(user.id)}>Delete</button></td>
            </tr>
          ))}
        </tbody>
      </table>
      <form
        className="inline-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (!form.email || form.password.length < 12) return
          onCreate(form)
          setForm({ name: '', email: '', role: 'viewer', password: '' })
        }}
      >
        <input placeholder="Name" value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
        <input placeholder="email" value={form.email} onChange={(event) => setForm({ ...form, email: event.target.value })} />
        <select value={form.role} onChange={(event) => setForm({ ...form, role: event.target.value as Role })}>
          <option value="viewer">viewer</option>
          <option value="operator">operator</option>
          <option value="admin">admin</option>
        </select>
        <input type="password" placeholder="password (12+ chars)" value={form.password} onChange={(event) => setForm({ ...form, password: event.target.value })} />
        <button type="submit">Add user</button>
      </form>
    </section>
  )
}

function ChannelsPanel({
  channels,
  onCreate,
  onUpdate,
  onDelete
}: {
  channels: NotificationChannel[]
  onCreate: (values: Partial<NotificationChannel>) => void
  onUpdate: (id: string, patch: Partial<NotificationChannel>) => void
  onDelete: (id: string) => void
}) {
  const [form, setForm] = useState<{ name: string; type: string; severity: Severity; secret: string; config: string }>({ name: '', type: 'webhook', severity: 'info', secret: '', config: '' })
  const [notice, setNotice] = useState('')

  async function test(id: string) {
    setNotice('Testing…')
    try {
      await testNotificationChannel(id)
      setNotice('Test delivered ✓')
    } catch (err) {
      setNotice(`Test failed: ${err instanceof Error ? err.message : String(err)}`)
    }
  }

  return (
    <section className="panel">
      <PanelTitle icon={Bell} title="Notification Channels" right={`${channels.length} configured`} />
      <div className="channel-list">
        {channels.map((channel) => (
          <div className="channel-row" key={channel.id}>
            <div>
              <strong>{channel.name}</strong>
              <span>{channel.type}{channel.secretSet ? ' · secret set' : ''}{channel.enabled ? '' : ' · disabled'}</span>
            </div>
            <div className="row-actions">
              <button className="secondary" onClick={() => onUpdate(channel.id, { enabled: !channel.enabled })}>{channel.enabled ? 'Disable' : 'Enable'}</button>
              <button className="secondary" onClick={() => test(channel.id)}>Test</button>
              <button className="secondary danger" onClick={() => onDelete(channel.id)}>Delete</button>
            </div>
          </div>
        ))}
      </div>
      {notice ? <p className="hint">{notice}</p> : null}
      <form
        className="inline-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (!form.name) return
          onCreate({ name: form.name, type: form.type, severity: form.severity, enabled: true, secret: form.secret || undefined, config: parseKeyValues(form.config) })
          setForm({ name: '', type: 'webhook', severity: 'info', secret: '', config: '' })
        }}
      >
        <input placeholder="Name" value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
        <select value={form.type} onChange={(event) => setForm({ ...form, type: event.target.value })}>
          <option value="webhook">webhook</option>
          <option value="discord">discord</option>
          <option value="slack">slack</option>
          <option value="telegram">telegram</option>
          <option value="email">email</option>
        </select>
        <select value={form.severity} onChange={(event) => setForm({ ...form, severity: event.target.value as Severity })}>
          <option value="info">info</option>
          <option value="warning">warning</option>
          <option value="critical">critical</option>
        </select>
        <input placeholder="secret (webhook URL / bot token / SMTP password)" value={form.secret} onChange={(event) => setForm({ ...form, secret: event.target.value })} />
        <textarea placeholder="config: key=value per line (e.g. chatId=123, host=smtp.local)" value={form.config} onChange={(event) => setForm({ ...form, config: event.target.value })} />
        <button type="submit">Add channel</button>
      </form>
    </section>
  )
}

function SchedulesPanel({
  schedules,
  instances,
  onCreate,
  onToggle,
  onDelete
}: {
  schedules: Schedule[]
  instances: Instance[]
  onCreate: (values: Partial<Schedule>) => void
  onToggle: (schedule: Schedule) => void
  onDelete: (id: string) => void
}) {
  const [form, setForm] = useState({ name: '', action: 'monitor', instanceId: instances[0]?.id ?? '', cron: '*/5 * * * *', timezone: 'UTC' })
  return (
    <section className="panel">
      <PanelTitle icon={CalendarClock} title="Schedules" right={`${schedules.filter((schedule) => schedule.enabled).length} enabled`} />
      <div className="schedule-list">
        {schedules.map((schedule) => (
          <div className="schedule-row" key={schedule.id}>
            <strong>{schedule.name}</strong>
            <span>{schedule.action}</span>
            <code>{schedule.cron}</code>
            <div className="row-actions">
              <button className="secondary" onClick={() => onToggle(schedule)}>{schedule.enabled ? 'Disable' : 'Enable'}</button>
              <button className="secondary danger" onClick={() => onDelete(schedule.id)}>Delete</button>
            </div>
          </div>
        ))}
      </div>
      <form
        className="inline-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (!form.name || !form.cron) return
          onCreate({ name: form.name, action: form.action, instanceId: form.instanceId || undefined, cron: form.cron, timezone: form.timezone })
          setForm({ ...form, name: '' })
        }}
      >
        <input placeholder="Name" value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
        <select value={form.action} onChange={(event) => setForm({ ...form, action: event.target.value })}>
          {['monitor', 'update', 'check-update', 'backup', 'restart', 'update-lgsm', 'validate'].map((action) => (
            <option key={action} value={action}>{action}</option>
          ))}
        </select>
        <select value={form.instanceId} onChange={(event) => setForm({ ...form, instanceId: event.target.value })}>
          <option value="">(global)</option>
          {instances.map((instance) => (
            <option key={instance.id} value={instance.id}>{instance.name}</option>
          ))}
        </select>
        <input placeholder="cron e.g. */5 * * * *" value={form.cron} onChange={(event) => setForm({ ...form, cron: event.target.value })} />
        <input placeholder="timezone" value={form.timezone} onChange={(event) => setForm({ ...form, timezone: event.target.value })} />
        <button type="submit">Add schedule</button>
      </form>
    </section>
  )
}

function HostRow({
  host,
  instances,
  onTest,
  onRename,
  onDelete
}: {
  host: Host
  instances: Instance[]
  onTest: (id: string) => void
  onRename: (id: string, name: string) => void
  onDelete: (id: string) => void
}) {
  return (
    <div className="host-row">
      <div className="host-head">
        <div>
          <strong>{host.name}</strong>
          <span>{host.address}:{host.sshPort}</span>
        </div>
        <StatusPill value={host.health} />
      </div>
      <div className="resource-bars">
        <Bar label="CPU" value={host.cpuPercent} />
        <Bar label="MEM" value={host.memoryPercent} />
        <Bar label="DISK" value={Math.max(0, Math.min(100, Math.round((host.diskFreeGb / 500) * 100)))} suffix={`${host.diskFreeGb} GB`} />
      </div>
      <div className="host-meta">
        <span>{host.os}</span>
        <span>{instances.length} instances</span>
      </div>
      <div className="row-actions">
        <button className="secondary" onClick={() => onTest(host.id)}>Test SSH</button>
        <button
          className="secondary"
          onClick={() => {
            const name = window.prompt('Rename host', host.name)
            if (name && name !== host.name) onRename(host.id, name)
          }}
        >
          Rename
        </button>
        <button
          className="secondary danger"
          onClick={() => {
            if (window.confirm(`Delete host ${host.name}? This also removes its instances.`)) onDelete(host.id)
          }}
        >
          Delete
        </button>
      </div>
    </div>
  )
}

function InstanceTable({
  snapshot,
  instances,
  selectedInstanceId,
  onSelect
}: {
  snapshot: DashboardSnapshot
  instances: Instance[]
  selectedInstanceId: string
  onSelect: (id: string) => void
}) {
  return (
    <table className="data-table instance-table">
      <thead>
        <tr>
          <th>Instance</th>
          <th>Host</th>
          <th>Status</th>
          <th>Players</th>
          <th>Ports</th>
          <th>Window</th>
        </tr>
      </thead>
      <tbody>
        {instances.map((instance) => {
          const host = snapshot.hosts.find((item) => item.id === instance.hostId)
          return (
            <tr key={instance.id} className={instance.id === selectedInstanceId ? 'selected' : ''} onClick={() => onSelect(instance.id)}>
              <td>
                <strong>{instance.name}</strong>
                <span>{instance.scriptName}</span>
              </td>
              <td>{host?.name ?? instance.hostId}</td>
              <td><StatusPill value={instance.status} /></td>
              <td>{instance.players.online}/{instance.players.max}</td>
              <td>{instance.ports.map((port) => `${port.number}/${port.protocol}`).join(', ')}</td>
              <td>{instance.maintenance.window}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

function PanelTitle({ icon: Icon, title, right }: { icon: typeof Server; title: string; right?: string }) {
  return (
    <div className="panel-title">
      <div><Icon size={18} /><h2>{title}</h2></div>
      {right ? <span>{right}</span> : null}
    </div>
  )
}

function Metric({ label, value, sub, tone }: { label: string; value: string | number; sub: string; tone: string }) {
  return (
    <div className={`metric tone-${tone}`}>
      <span>{label}</span>
      <strong>{value}</strong>
      <small>{sub}</small>
    </div>
  )
}

function StatusPill({ value, tone }: { value: string; tone?: string }) {
  return <span className={`status tone-${tone ?? statusTone[value] ?? 'neutral'}`}>{value}</span>
}

function ActionButton({
  icon: Icon,
  label,
  tone = 'neutral',
  busy,
  onClick
}: {
  icon: typeof Play
  label: string
  tone?: string
  busy?: boolean
  onClick: () => void
}) {
  return (
    <button className={`action-button tone-${tone}`} disabled={busy} onClick={onClick}>
      <Icon size={17} />
      <span>{busy ? 'Queued' : label}</span>
    </button>
  )
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div className="detail">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  )
}

function Bar({ label, value, suffix }: { label: string; value: number; suffix?: string }) {
  return (
    <div className="bar-line">
      <span>{label}</span>
      <div className="bar-track"><i style={{ width: `${Math.max(0, Math.min(100, value))}%` }} /></div>
      <small>{suffix ?? `${value}%`}</small>
    </div>
  )
}

function severityTone(severity: Severity) {
  if (severity === 'critical') return 'danger'
  if (severity === 'warning') return 'warn'
  return 'neutral'
}

function relative(value?: string) {
  if (!value) return '-'
  const delta = Date.now() - new Date(value).getTime()
  const minutes = Math.round(delta / 60_000)
  if (minutes < 0) return 'scheduled'
  if (minutes < 1) return 'now'
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours}h ago`
  return `${Math.round(hours / 24)}d ago`
}

function localJob(instance: Instance, action: string, confirmed: boolean): Job {
  const now = new Date().toISOString()
  const status: JobStatus = action === 'update' ? 'running' : 'queued'
  return {
    id: `local-${action}-${Date.now()}`,
    type: action,
    status,
    hostId: instance.hostId,
    instanceId: instance.id,
    command: `cd '${instance.installPath}' && ./'${instance.scriptName}' '${action}'`,
    dangerous: (DANGEROUS_ACTIONS as readonly string[]).includes(action),
    confirmed,
    createdAt: now,
    updatedAt: now,
    logs: [{ at: now, stream: 'stdout', line: 'local preview job created' }]
  }
}
