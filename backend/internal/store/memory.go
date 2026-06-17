package store

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type MemoryStore struct {
	mu                   sync.RWMutex
	jobLogRetention      int
	auditRetention       int
	users                map[string]domain.User
	sessions             map[string]domain.Session
	hosts                map[string]domain.Host
	games                map[string]domain.Game
	instances            map[string]domain.Instance
	jobs                 map[string]domain.Job
	schedules            map[string]domain.Schedule
	updates              map[string]domain.Update
	notificationChannels map[string]domain.NotificationChannel
	notifications        map[string]domain.Notification
	audit                map[string]domain.AuditEvent
}

func NewMemoryStore() *MemoryStore {
	now := time.Now().UTC()
	store := &MemoryStore{
		users:                map[string]domain.User{},
		sessions:             map[string]domain.Session{},
		hosts:                map[string]domain.Host{},
		games:                map[string]domain.Game{},
		instances:            map[string]domain.Instance{},
		jobs:                 map[string]domain.Job{},
		schedules:            map[string]domain.Schedule{},
		updates:              map[string]domain.Update{},
		notificationChannels: map[string]domain.NotificationChannel{},
		notifications:        map[string]domain.Notification{},
		audit:                map[string]domain.AuditEvent{},
	}

	store.games["cs2"] = domain.Game{ID: "cs2", Name: "Counter-Strike 2", ScriptName: "cs2server", SteamAppID: "730", DefaultPort: 27015, Tags: []string{"steamcmd", "source2"}}
	store.games["rust"] = domain.Game{ID: "rust", Name: "Rust", ScriptName: "rustserver", SteamAppID: "258550", DefaultPort: 28015, Tags: []string{"steamcmd", "survival"}}
	store.games["gmod"] = domain.Game{ID: "gmod", Name: "Garry's Mod", ScriptName: "gmodserver", SteamAppID: "4020", DefaultPort: 27015, Tags: []string{"steamcmd", "source"}}
	store.games["valheim"] = domain.Game{ID: "valheim", Name: "Valheim", ScriptName: "vhserver", SteamAppID: "896660", DefaultPort: 2456, Tags: []string{"steamcmd", "survival"}}

	host := domain.Host{
		ID: "host-edge-01", Name: "edge-01", Address: "10.10.4.21", SSHPort: 22, Username: "lgsm-provisioner",
		AccessMode: "sudo-provisioner", Labels: map[string]string{"region": "ams", "tier": "production"},
		Health: domain.HealthHealthy, OS: "Ubuntu 24.04 LTS", Kernel: "6.8", DiskFreeGB: 412, CPUPercent: 18, MemoryPercent: 44,
		LastCheckedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	store.hosts[host.ID] = host

	instance := domain.Instance{
		ID: "inst-cs2-alpha", HostID: host.ID, Name: "CS2 Alpha", GameID: "cs2", LinuxUser: "cs2server",
		InstallPath: "/home/cs2server", ScriptName: "cs2server", ConfigPath: "/home/cs2server/lgsm/config-lgsm/cs2server/cs2server.cfg",
		Status: domain.InstanceOnline, Ports: []domain.Port{{Name: "game", Protocol: "udp", Number: 27015}, {Name: "query", Protocol: "udp", Number: 27016}},
		AllowedRoots: []domain.AllowedRoot{
			{Name: "LinuxGSM config", Path: "/home/cs2server/lgsm/config-lgsm/cs2server", ReadOnly: false},
			{Name: "serverfiles", Path: "/home/cs2server/serverfiles", ReadOnly: false},
			{Name: "logs", Path: "/home/cs2server/log", ReadOnly: true},
			{Name: "backups", Path: "/home/cs2server/lgsm/backup", ReadOnly: false},
		},
		Players:        domain.PlayerState{Online: 8, Max: 24},
		Maintenance:    domain.MaintenancePolicy{Mode: "window", Window: "Sun 03:00-05:00", Timezone: "Europe/Copenhagen", AutoApply: false},
		ConfigSnapshot: map[string]string{"defaultmap": "de_nuke", "maxplayers": "24", "tickrate": "128"},
		CreatedAt:      now, UpdatedAt: now,
	}
	store.instances[instance.ID] = instance

	job := domain.Job{ID: "job-seed-monitor", Type: "monitor", Status: domain.JobSucceeded, HostID: host.ID, InstanceID: instance.ID, Command: "./cs2server monitor", CreatedAt: now.Add(-12 * time.Minute), UpdatedAt: now.Add(-11 * time.Minute)}
	started := now.Add(-12 * time.Minute)
	completed := now.Add(-11 * time.Minute)
	exit := 0
	job.StartedAt = &started
	job.CompletedAt = &completed
	job.ExitCode = &exit
	job.Logs = []domain.JobLog{{At: started, Stream: "stdout", Line: "LinuxGSM monitor: server is online"}}
	store.jobs[job.ID] = job

	store.schedules["sched-monitor"] = domain.Schedule{ID: "sched-monitor", Name: "Production monitor", Action: "monitor", InstanceID: instance.ID, Cron: "*/5 * * * *", Timezone: "Europe/Copenhagen", Enabled: true, LastRunAt: &completed, CreatedAt: now, UpdatedAt: now}
	store.updates["upd-cs2-alpha"] = domain.Update{ID: "upd-cs2-alpha", InstanceID: instance.ID, GameVersion: "pending", Status: "detected", DetectedAt: now.Add(-2 * time.Hour)}
	store.notificationChannels["chan-discord"] = domain.NotificationChannel{ID: "chan-discord", Name: "Ops Discord", Type: "discord", Enabled: true, Severity: domain.SeverityWarning, Filters: map[string]string{"tier": "production"}, CreatedAt: now, UpdatedAt: now}
	store.notifications["note-update"] = domain.Notification{ID: "note-update", Type: "update_available", Severity: domain.SeverityWarning, Title: "Update available", Body: "CS2 Alpha has an update pending approval.", HostID: host.ID, InstanceID: instance.ID, CreatedAt: now.Add(-2 * time.Hour)}
	store.audit["audit-bootstrap"] = domain.AuditEvent{ID: "audit-bootstrap", Action: "system.seeded", TargetType: "system", CreatedAt: now}

	return store
}

func (s *MemoryStore) Close() error { return nil }

func (s *MemoryStore) SetRetention(jobLogRetention, auditRetention int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobLogRetention = jobLogRetention
	s.auditRetention = auditRetention
}

func (s *MemoryStore) SetupComplete(ctx context.Context) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users) > 0, nil
}

func (s *MemoryStore) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.users {
		if strings.EqualFold(existing.Email, user.Email) {
			return domain.User{}, ErrAlreadyExists
		}
	}
	s.users[user.ID] = user
	return user, nil
}

func (s *MemoryStore) UpdateUser(ctx context.Context, user domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user.ID]; !ok {
		return domain.User{}, ErrNotFound
	}
	s.users[user.ID] = user
	return user, nil
}

func (s *MemoryStore) DeleteUser(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return ErrNotFound
	}
	delete(s.users, id)
	return nil
}

func (s *MemoryStore) GetUser(ctx context.Context, id string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[id]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	return user, nil
}

func (s *MemoryStore) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, user := range s.users {
		if strings.EqualFold(user.Email, email) {
			return user, nil
		}
	}
	return domain.User{}, ErrNotFound
}

func (s *MemoryStore) ListUsers(ctx context.Context) ([]domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.users, func(a, b domain.User) bool { return a.Email < b.Email }), nil
}

func (s *MemoryStore) CreateSession(ctx context.Context, session domain.Session) (domain.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.Token] = session
	return session, nil
}

func (s *MemoryStore) GetSession(ctx context.Context, token string) (domain.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[token]
	if !ok || time.Now().UTC().After(session.ExpiresAt) {
		return domain.Session{}, ErrNotFound
	}
	return session, nil
}

func (s *MemoryStore) DeleteSession(ctx context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
	return nil
}

func (s *MemoryStore) PurgeExpiredSessions(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	removed := 0
	for token, session := range s.sessions {
		if now.After(session.ExpiresAt) {
			delete(s.sessions, token)
			removed++
		}
	}
	return removed, nil
}

func (s *MemoryStore) CreateHost(ctx context.Context, host domain.Host) (domain.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosts[host.ID] = host
	return host, nil
}

func (s *MemoryStore) UpdateHost(ctx context.Context, host domain.Host) (domain.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.hosts[host.ID]; !ok {
		return domain.Host{}, ErrNotFound
	}
	s.hosts[host.ID] = host
	return host, nil
}

func (s *MemoryStore) DeleteHost(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.hosts[id]; !ok {
		return ErrNotFound
	}
	delete(s.hosts, id)
	return nil
}

func (s *MemoryStore) GetHost(ctx context.Context, id string) (domain.Host, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	host, ok := s.hosts[id]
	if !ok {
		return domain.Host{}, ErrNotFound
	}
	return host, nil
}

func (s *MemoryStore) ListHosts(ctx context.Context) ([]domain.Host, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.hosts, func(a, b domain.Host) bool { return a.Name < b.Name }), nil
}

func (s *MemoryStore) ListGames(ctx context.Context) ([]domain.Game, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.games, func(a, b domain.Game) bool { return a.Name < b.Name }), nil
}

func (s *MemoryStore) CreateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instances[instance.ID] = instance
	return instance, nil
}

func (s *MemoryStore) UpdateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.instances[instance.ID]; !ok {
		return domain.Instance{}, ErrNotFound
	}
	s.instances[instance.ID] = instance
	return instance, nil
}

func (s *MemoryStore) GetInstance(ctx context.Context, id string) (domain.Instance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	instance, ok := s.instances[id]
	if !ok {
		return domain.Instance{}, ErrNotFound
	}
	return instance, nil
}

func (s *MemoryStore) ListInstances(ctx context.Context) ([]domain.Instance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.instances, func(a, b domain.Instance) bool { return a.Name < b.Name }), nil
}

func (s *MemoryStore) CreateJob(ctx context.Context, job domain.Job) (domain.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
	return job, nil
}

func (s *MemoryStore) UpdateJob(ctx context.Context, job domain.Job) (domain.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[job.ID]; !ok {
		return domain.Job{}, ErrNotFound
	}
	s.jobs[job.ID] = job
	return job, nil
}

func (s *MemoryStore) AppendJobLog(ctx context.Context, jobID string, line domain.JobLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[jobID]
	if !ok {
		return ErrNotFound
	}
	job.Logs = append(job.Logs, line)
	if s.jobLogRetention > 0 && len(job.Logs) > s.jobLogRetention {
		job.Logs = append([]domain.JobLog(nil), job.Logs[len(job.Logs)-s.jobLogRetention:]...)
	}
	job.UpdatedAt = line.At
	s.jobs[jobID] = job
	return nil
}

func (s *MemoryStore) GetJob(ctx context.Context, id string) (domain.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return domain.Job{}, ErrNotFound
	}
	return job, nil
}

func (s *MemoryStore) ListJobs(ctx context.Context) ([]domain.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.jobs, func(a, b domain.Job) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}

func (s *MemoryStore) ListSchedules(ctx context.Context) ([]domain.Schedule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.schedules, func(a, b domain.Schedule) bool { return a.Name < b.Name }), nil
}

func (s *MemoryStore) CreateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.schedules[schedule.ID] = schedule
	return schedule, nil
}

func (s *MemoryStore) UpdateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.schedules[schedule.ID]; !ok {
		return domain.Schedule{}, ErrNotFound
	}
	s.schedules[schedule.ID] = schedule
	return schedule, nil
}

func (s *MemoryStore) DeleteSchedule(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.schedules[id]; !ok {
		return ErrNotFound
	}
	delete(s.schedules, id)
	return nil
}

func (s *MemoryStore) GetSchedule(ctx context.Context, id string) (domain.Schedule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	schedule, ok := s.schedules[id]
	if !ok {
		return domain.Schedule{}, ErrNotFound
	}
	return schedule, nil
}

func (s *MemoryStore) ListUpdates(ctx context.Context) ([]domain.Update, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.updates, func(a, b domain.Update) bool { return a.DetectedAt.After(b.DetectedAt) }), nil
}

func (s *MemoryStore) CreateUpdate(ctx context.Context, update domain.Update) (domain.Update, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates[update.ID] = update
	return update, nil
}

func (s *MemoryStore) UpdateUpdate(ctx context.Context, update domain.Update) (domain.Update, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.updates[update.ID]; !ok {
		return domain.Update{}, ErrNotFound
	}
	s.updates[update.ID] = update
	return update, nil
}

func (s *MemoryStore) GetUpdate(ctx context.Context, id string) (domain.Update, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	update, ok := s.updates[id]
	if !ok {
		return domain.Update{}, ErrNotFound
	}
	return update, nil
}

func (s *MemoryStore) ListNotificationChannels(ctx context.Context) ([]domain.NotificationChannel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.notificationChannels, func(a, b domain.NotificationChannel) bool { return a.Name < b.Name }), nil
}

func (s *MemoryStore) CreateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notificationChannels[channel.ID] = channel
	return channel, nil
}

func (s *MemoryStore) UpdateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notificationChannels[channel.ID]; !ok {
		return domain.NotificationChannel{}, ErrNotFound
	}
	s.notificationChannels[channel.ID] = channel
	return channel, nil
}

func (s *MemoryStore) DeleteNotificationChannel(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notificationChannels[id]; !ok {
		return ErrNotFound
	}
	delete(s.notificationChannels, id)
	return nil
}

func (s *MemoryStore) GetNotificationChannel(ctx context.Context, id string) (domain.NotificationChannel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	channel, ok := s.notificationChannels[id]
	if !ok {
		return domain.NotificationChannel{}, ErrNotFound
	}
	return channel, nil
}

func (s *MemoryStore) ListNotifications(ctx context.Context) ([]domain.Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.notifications, func(a, b domain.Notification) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}

func (s *MemoryStore) CreateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifications[notification.ID] = notification
	return notification, nil
}

func (s *MemoryStore) UpdateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notifications[notification.ID]; !ok {
		return domain.Notification{}, ErrNotFound
	}
	s.notifications[notification.ID] = notification
	return notification, nil
}

func (s *MemoryStore) GetNotification(ctx context.Context, id string) (domain.Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	notification, ok := s.notifications[id]
	if !ok {
		return domain.Notification{}, ErrNotFound
	}
	return notification, nil
}

func (s *MemoryStore) CreateAuditEvent(ctx context.Context, event domain.AuditEvent) (domain.AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit[event.ID] = event
	if s.auditRetention > 0 && len(s.audit) > s.auditRetention {
		s.evictOldestAudit(len(s.audit) - s.auditRetention)
	}
	return event, nil
}

// evictOldestAudit removes the n oldest audit events. The caller holds s.mu.
func (s *MemoryStore) evictOldestAudit(n int) {
	events := make([]domain.AuditEvent, 0, len(s.audit))
	for _, e := range s.audit {
		events = append(events, e)
	}
	sort.Slice(events, func(i, j int) bool { return events[i].CreatedAt.Before(events[j].CreatedAt) })
	for i := 0; i < n && i < len(events); i++ {
		delete(s.audit, events[i].ID)
	}
}

func (s *MemoryStore) ListAuditEvents(ctx context.Context) ([]domain.AuditEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedValues(s.audit, func(a, b domain.AuditEvent) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}

func (s *MemoryStore) Snapshot(ctx context.Context) (domain.DashboardSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return domain.DashboardSnapshot{
		Users:                sortedValues(s.users, func(a, b domain.User) bool { return a.Email < b.Email }),
		Hosts:                sortedValues(s.hosts, func(a, b domain.Host) bool { return a.Name < b.Name }),
		Games:                sortedValues(s.games, func(a, b domain.Game) bool { return a.Name < b.Name }),
		Instances:            sortedValues(s.instances, func(a, b domain.Instance) bool { return a.Name < b.Name }),
		Jobs:                 sortedValues(s.jobs, func(a, b domain.Job) bool { return a.CreatedAt.After(b.CreatedAt) }),
		Schedules:            sortedValues(s.schedules, func(a, b domain.Schedule) bool { return a.Name < b.Name }),
		Updates:              sortedValues(s.updates, func(a, b domain.Update) bool { return a.DetectedAt.After(b.DetectedAt) }),
		NotificationChannels: sortedValues(s.notificationChannels, func(a, b domain.NotificationChannel) bool { return a.Name < b.Name }),
		Notifications:        sortedValues(s.notifications, func(a, b domain.Notification) bool { return a.CreatedAt.After(b.CreatedAt) }),
		Audit:                sortedValues(s.audit, func(a, b domain.AuditEvent) bool { return a.CreatedAt.After(b.CreatedAt) }),
	}, nil
}

// replaceAll loads persisted state into the in-memory read model. Sessions are
// loaded explicitly (they are not part of the dashboard snapshot), and the
// seeded game catalog is preserved when the snapshot carries none.
func (s *MemoryStore) replaceAll(snapshot domain.DashboardSnapshot, sessions []domain.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = mapUsers(snapshot.Users)
	s.hosts = mapHosts(snapshot.Hosts)
	s.instances = mapInstances(snapshot.Instances)
	s.jobs = mapJobs(snapshot.Jobs)
	s.schedules = mapSchedules(snapshot.Schedules)
	s.updates = mapUpdates(snapshot.Updates)
	s.notificationChannels = mapNotificationChannels(snapshot.NotificationChannels)
	s.notifications = mapNotifications(snapshot.Notifications)
	s.audit = mapAudit(snapshot.Audit)
	if len(snapshot.Games) > 0 {
		s.games = mapGames(snapshot.Games)
	}
	s.sessions = map[string]domain.Session{}
	for _, session := range sessions {
		s.sessions[session.Token] = session
	}
}

func sortedValues[T any](items map[string]T, less func(a, b T) bool) []T {
	values := make([]T, 0, len(items))
	for _, value := range items {
		values = append(values, value)
	}
	sort.Slice(values, func(i, j int) bool { return less(values[i], values[j]) })
	return values
}

func mapUsers(items []domain.User) map[string]domain.User {
	result := map[string]domain.User{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapHosts(items []domain.Host) map[string]domain.Host {
	result := map[string]domain.Host{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapGames(items []domain.Game) map[string]domain.Game {
	result := map[string]domain.Game{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapInstances(items []domain.Instance) map[string]domain.Instance {
	result := map[string]domain.Instance{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapJobs(items []domain.Job) map[string]domain.Job {
	result := map[string]domain.Job{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapSchedules(items []domain.Schedule) map[string]domain.Schedule {
	result := map[string]domain.Schedule{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapUpdates(items []domain.Update) map[string]domain.Update {
	result := map[string]domain.Update{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapNotificationChannels(items []domain.NotificationChannel) map[string]domain.NotificationChannel {
	result := map[string]domain.NotificationChannel{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapNotifications(items []domain.Notification) map[string]domain.Notification {
	result := map[string]domain.Notification{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func mapAudit(items []domain.AuditEvent) map[string]domain.AuditEvent {
	result := map[string]domain.AuditEvent{}
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}
