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
import { cancelJob, createHost, createInstance, fetchDashboard, fetchSession, login, mockSnapshot, runInstanceAction, setup, testHost } from './api'
import type { DashboardSnapshot, Host, Instance, Job, JobStatus, Severity } from './types'
import { DANGEROUS_ACTIONS, defaultAllowedRoots, deriveGameDefaults, instanceConfigPath } from './lib/wizard'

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
          />
        ) : null}

        {view === 'files' && selectedInstance ? <FilesView instance={selectedInstance} /> : null}
        {view === 'updates' ? <UpdatesView snapshot={snapshot} /> : null}
        {view === 'jobs' ? <JobsView snapshot={snapshot} selectedJob={selectedJob} setSelectedJobId={setSelectedJobId} onCancelJob={handleCancelJob} /> : null}
        {view === 'admin' ? <AdminView snapshot={snapshot} /> : null}
      </main>
      {wizardOpen ? (
        <AddServerWizard
          snapshot={snapshot}
          source={source}
          onClose={() => setWizardOpen(false)}
          onComplete={handleWizardComplete}
        />
      ) : null}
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
  onSelectInstance
}: {
  snapshot: DashboardSnapshot
  instances: Instance[]
  selectedInstanceId: string
  onSelectInstance: (id: string) => void
}) {
  return (
    <div className="fleet-grid">
      <section className="panel host-panel">
        <PanelTitle icon={Server} title="Hosts" right={`${snapshot.hosts.length} connected`} />
        <div className="host-list">
          {snapshot.hosts.map((host) => (
            <HostRow key={host.id} host={host} instances={snapshot.instances.filter((instance) => instance.hostId === host.id)} />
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
  onAction
}: {
  instance: Instance
  host?: Host
  snapshot: DashboardSnapshot
  configDraft: Record<string, string>
  setConfigDraft: (value: Record<string, string>) => void
  busyAction: string | null
  onAction: (action: string, confirmed?: boolean) => void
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
          <button className="secondary">Snapshot</button>
          <button>Save Config</button>
        </div>
      </section>
      <section className="panel console-panel">
        <PanelTitle icon={TerminalSquare} title="Console" right={instance.status} />
        <pre className="console-lines">{`tmux: ${instance.scriptName}\nstatus: ${instance.status}\nplayers: ${instance.players.online}/${instance.players.max}\nready for guarded input`}</pre>
        <div className="console-input">
          <input placeholder="say Server maintenance in 10 minutes" />
          <button>Send</button>
        </div>
      </section>
    </div>
  )
}

function FilesView({ instance }: { instance: Instance }) {
  return (
    <div className="files-grid">
      <section className="panel roots-panel">
        <PanelTitle icon={FolderTree} title="Allowed Roots" right={`${instance.allowedRoots.length} roots`} />
        <div className="root-list">
          {instance.allowedRoots.map((root) => (
            <div className="root-row" key={root.path}>
              <div>
                <strong>{root.name}</strong>
                <span>{root.path}</span>
              </div>
              <StatusPill value={root.readOnly ? 'read-only' : 'writable'} tone={root.readOnly ? 'neutral' : 'ok'} />
            </div>
          ))}
        </div>
      </section>
      <section className="panel file-table-panel">
        <PanelTitle icon={Database} title="Recent Files" right={instance.linuxUser} />
        <table className="data-table">
          <thead>
            <tr>
              <th>Name</th>
              <th>Mode</th>
              <th>Owner</th>
              <th>Size</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {[
              ['server.cfg', '0640', instance.linuxUser, '6 KB'],
              ['lgsm.log', '0644', instance.linuxUser, '1.8 MB'],
              ['backup-2026-06-08.tar.gz', '0600', instance.linuxUser, '2.4 GB']
            ].map(([name, mode, owner, size]) => (
              <tr key={name}>
                <td>{name}</td>
                <td>{mode}</td>
                <td>{owner}</td>
                <td>{size}</td>
                <td className="row-actions">
                  <button className="icon-button" aria-label={`Open ${name}`}>
                    <FolderTree size={16} />
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  )
}

function UpdatesView({ snapshot }: { snapshot: DashboardSnapshot }) {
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
                  <td className="row-actions"><button>Approve</button><button className="secondary">Defer</button></td>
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
  onCancelJob
}: {
  snapshot: DashboardSnapshot
  selectedJob?: Job
  setSelectedJobId: (id: string) => void
  onCancelJob: (id: string) => void
}) {
  const cancelable = selectedJob && (selectedJob.status === 'running' || selectedJob.status === 'queued')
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
          {(selectedJob?.logs?.length ? selectedJob.logs : [{ at: new Date().toISOString(), stream: 'stdout', line: 'no log lines' }])
            .map((line) => `[${line.stream}] ${line.line}`)
            .join('\n')}
        </pre>
      </section>
    </div>
  )
}

function AdminView({ snapshot }: { snapshot: DashboardSnapshot }) {
  return (
    <div className="admin-grid">
      <section className="panel">
        <PanelTitle icon={UserCog} title="Users" right={`${snapshot.users.length} accounts`} />
        <table className="data-table">
          <tbody>
            {snapshot.users.map((user) => (
              <tr key={user.id}>
                <td>{user.name}</td>
                <td>{user.email}</td>
                <td><StatusPill value={user.role} tone={user.role === 'admin' ? 'danger' : user.role === 'operator' ? 'warn' : 'neutral'} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section className="panel">
        <PanelTitle icon={Bell} title="Notification Channels" right={`${snapshot.notificationChannels.length} configured`} />
        <div className="channel-list">
          {snapshot.notificationChannels.map((channel) => (
            <div className="channel-row" key={channel.id}>
              <div>
                <strong>{channel.name}</strong>
                <span>{channel.type}{channel.secretSet ? ' · secret set' : ''}{channel.enabled ? '' : ' · disabled'}</span>
              </div>
              <StatusPill value={channel.severity} tone={severityTone(channel.severity)} />
            </div>
          ))}
        </div>
      </section>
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

function HostRow({ host, instances }: { host: Host; instances: Instance[] }) {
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
