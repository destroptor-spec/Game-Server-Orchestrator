package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

// PostgresStore persists state to per-entity tables. It keeps an in-memory read
// model (the embedded MemoryStore) loaded at startup; reads are served from
// memory while every mutation writes through to the affected row only — no
// whole-state snapshot is rewritten.
type PostgresStore struct {
	*MemoryStore
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	s := &PostgresStore{MemoryStore: NewMemoryStore(), pool: pool}
	if err := s.loadState(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *PostgresStore) Close() error {
	if s.pool != nil {
		s.pool.Close()
	}
	return nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// loadState seeds an empty database with the demo data already present in the
// in-memory store, or hydrates the read model from existing rows.
func (s *PostgresStore) loadState(ctx context.Context) error {
	fresh, err := s.isFresh(ctx)
	if err != nil {
		return err
	}
	if fresh {
		return s.persistSeed(ctx)
	}

	var snapshot domain.DashboardSnapshot
	if snapshot.Users, err = s.loadUsers(ctx); err != nil {
		return err
	}
	if snapshot.Hosts, err = s.loadHosts(ctx); err != nil {
		return err
	}
	if snapshot.Games, err = s.loadGames(ctx); err != nil {
		return err
	}
	if snapshot.Instances, err = s.loadInstances(ctx); err != nil {
		return err
	}
	if snapshot.Jobs, err = s.loadJobs(ctx); err != nil {
		return err
	}
	if snapshot.Schedules, err = s.loadSchedules(ctx); err != nil {
		return err
	}
	if snapshot.Updates, err = s.loadUpdates(ctx); err != nil {
		return err
	}
	if snapshot.NotificationChannels, err = s.loadChannels(ctx); err != nil {
		return err
	}
	if snapshot.Notifications, err = s.loadNotifications(ctx); err != nil {
		return err
	}
	if snapshot.Audit, err = s.loadAudit(ctx); err != nil {
		return err
	}
	sessions, err := s.loadSessions(ctx)
	if err != nil {
		return err
	}
	s.replaceAll(snapshot, sessions)
	return nil
}

func (s *PostgresStore) isFresh(ctx context.Context) (bool, error) {
	var count int
	err := s.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM hosts)").Scan(&count)
	return count == 0, err
}

func (s *PostgresStore) persistSeed(ctx context.Context) error {
	snapshot, err := s.MemoryStore.Snapshot(ctx)
	if err != nil {
		return err
	}
	for _, u := range snapshot.Users {
		if err := s.upsertUser(ctx, u); err != nil {
			return err
		}
	}
	for _, h := range snapshot.Hosts {
		if err := s.upsertHost(ctx, h); err != nil {
			return err
		}
	}
	for _, i := range snapshot.Instances {
		if err := s.upsertInstance(ctx, i); err != nil {
			return err
		}
	}
	for _, j := range snapshot.Jobs {
		if err := s.upsertJob(ctx, j); err != nil {
			return err
		}
	}
	for _, sc := range snapshot.Schedules {
		if err := s.upsertSchedule(ctx, sc); err != nil {
			return err
		}
	}
	for _, u := range snapshot.Updates {
		if err := s.upsertUpdate(ctx, u); err != nil {
			return err
		}
	}
	for _, c := range snapshot.NotificationChannels {
		if err := s.upsertChannel(ctx, c); err != nil {
			return err
		}
	}
	for _, n := range snapshot.Notifications {
		if err := s.upsertNotification(ctx, n); err != nil {
			return err
		}
	}
	for _, a := range snapshot.Audit {
		if err := s.upsertAudit(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

// --- Users ---

func (s *PostgresStore) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := s.MemoryStore.CreateUser(ctx, user)
	if err != nil {
		return result, err
	}
	return result, s.upsertUser(ctx, result)
}

func (s *PostgresStore) UpdateUser(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := s.MemoryStore.UpdateUser(ctx, user)
	if err != nil {
		return result, err
	}
	return result, s.upsertUser(ctx, result)
}

func (s *PostgresStore) DeleteUser(ctx context.Context, id string) error {
	if err := s.MemoryStore.DeleteUser(ctx, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	return err
}

func (s *PostgresStore) upsertUser(ctx context.Context, u domain.User) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id,name,email,role,password_hash,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, email=EXCLUDED.email, role=EXCLUDED.role,
			password_hash=EXCLUDED.password_hash, updated_at=EXCLUDED.updated_at`,
		u.ID, u.Name, u.Email, string(u.Role), u.PasswordHash, u.CreatedAt, u.UpdatedAt)
	return err
}

func (s *PostgresStore) loadUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,name,email,role,password_hash,created_at,updated_at FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []domain.User
	for rows.Next() {
		var u domain.User
		var role string
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &role, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		u.Role = domain.Role(role)
		users = append(users, u)
	}
	return users, rows.Err()
}

// --- Sessions ---

func (s *PostgresStore) CreateSession(ctx context.Context, session domain.Session) (domain.Session, error) {
	result, err := s.MemoryStore.CreateSession(ctx, session)
	if err != nil {
		return result, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sessions (token,user_id,csrf_token,expires_at,created_at)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (token) DO UPDATE SET
			user_id=EXCLUDED.user_id, csrf_token=EXCLUDED.csrf_token, expires_at=EXCLUDED.expires_at`,
		result.Token, result.UserID, result.CSRFToken, result.ExpiresAt, result.CreatedAt)
	return result, err
}

func (s *PostgresStore) DeleteSession(ctx context.Context, token string) error {
	if err := s.MemoryStore.DeleteSession(ctx, token); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM sessions WHERE token=$1", token)
	return err
}

func (s *PostgresStore) PurgeExpiredSessions(ctx context.Context) (int, error) {
	n, err := s.MemoryStore.PurgeExpiredSessions(ctx)
	if err != nil {
		return n, err
	}
	_, err = s.pool.Exec(ctx, "DELETE FROM sessions WHERE expires_at < now()")
	return n, err
}

func (s *PostgresStore) loadSessions(ctx context.Context) ([]domain.Session, error) {
	rows, err := s.pool.Query(ctx, "SELECT token,user_id,csrf_token,expires_at,created_at FROM sessions WHERE expires_at > now()")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []domain.Session
	for rows.Next() {
		var sess domain.Session
		if err := rows.Scan(&sess.Token, &sess.UserID, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

// --- Hosts ---

func (s *PostgresStore) CreateHost(ctx context.Context, host domain.Host) (domain.Host, error) {
	result, err := s.MemoryStore.CreateHost(ctx, host)
	if err != nil {
		return result, err
	}
	return result, s.upsertHost(ctx, result)
}

func (s *PostgresStore) UpdateHost(ctx context.Context, host domain.Host) (domain.Host, error) {
	result, err := s.MemoryStore.UpdateHost(ctx, host)
	if err != nil {
		return result, err
	}
	return result, s.upsertHost(ctx, result)
}

func (s *PostgresStore) DeleteHost(ctx context.Context, id string) error {
	if err := s.MemoryStore.DeleteHost(ctx, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM hosts WHERE id=$1", id)
	return err
}

func (s *PostgresStore) upsertHost(ctx context.Context, h domain.Host) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO hosts (id,name,address,ssh_port,username,access_mode,credential_ref,labels,health,os,kernel,disk_free_gb,cpu_percent,memory_percent,last_checked_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, address=EXCLUDED.address, ssh_port=EXCLUDED.ssh_port, username=EXCLUDED.username,
			access_mode=EXCLUDED.access_mode, credential_ref=EXCLUDED.credential_ref, labels=EXCLUDED.labels,
			health=EXCLUDED.health, os=EXCLUDED.os, kernel=EXCLUDED.kernel, disk_free_gb=EXCLUDED.disk_free_gb,
			cpu_percent=EXCLUDED.cpu_percent, memory_percent=EXCLUDED.memory_percent, last_checked_at=EXCLUDED.last_checked_at,
			updated_at=EXCLUDED.updated_at`,
		h.ID, h.Name, h.Address, h.SSHPort, h.Username, h.AccessMode, nullable(h.CredentialRef), strMap(h.Labels),
		string(h.Health), nullable(h.OS), nullable(h.Kernel), h.DiskFreeGB, h.CPUPercent, h.MemoryPercent,
		h.LastCheckedAt, h.CreatedAt, h.UpdatedAt)
	return err
}

func (s *PostgresStore) loadHosts(ctx context.Context) ([]domain.Host, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,name,address,ssh_port,username,access_mode,credential_ref,labels,health,os,kernel,disk_free_gb,cpu_percent,memory_percent,last_checked_at,created_at,updated_at FROM hosts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hosts []domain.Host
	for rows.Next() {
		var h domain.Host
		var health string
		var credentialRef, os, kernel *string
		if err := rows.Scan(&h.ID, &h.Name, &h.Address, &h.SSHPort, &h.Username, &h.AccessMode, &credentialRef, &h.Labels,
			&health, &os, &kernel, &h.DiskFreeGB, &h.CPUPercent, &h.MemoryPercent, &h.LastCheckedAt, &h.CreatedAt, &h.UpdatedAt); err != nil {
			return nil, err
		}
		h.Health = domain.HealthState(health)
		h.CredentialRef = derefString(credentialRef)
		h.OS = derefString(os)
		h.Kernel = derefString(kernel)
		hosts = append(hosts, h)
	}
	return hosts, rows.Err()
}

// --- Games (read-only catalog) ---

func (s *PostgresStore) loadGames(ctx context.Context) ([]domain.Game, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,name,script_name,steam_app_id,default_port,tags FROM games")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var games []domain.Game
	for rows.Next() {
		var g domain.Game
		var steam *string
		if err := rows.Scan(&g.ID, &g.Name, &g.ScriptName, &steam, &g.DefaultPort, &g.Tags); err != nil {
			return nil, err
		}
		g.SteamAppID = derefString(steam)
		games = append(games, g)
	}
	return games, rows.Err()
}

// --- Instances ---

func (s *PostgresStore) CreateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error) {
	result, err := s.MemoryStore.CreateInstance(ctx, instance)
	if err != nil {
		return result, err
	}
	return result, s.upsertInstance(ctx, result)
}

func (s *PostgresStore) UpdateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error) {
	result, err := s.MemoryStore.UpdateInstance(ctx, instance)
	if err != nil {
		return result, err
	}
	return result, s.upsertInstance(ctx, result)
}

func (s *PostgresStore) upsertInstance(ctx context.Context, i domain.Instance) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO instances (id,host_id,name,game_id,linux_user,install_path,script_name,config_path,status,ports,allowed_roots,players,maintenance,config_snapshot,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (id) DO UPDATE SET
			host_id=EXCLUDED.host_id, name=EXCLUDED.name, game_id=EXCLUDED.game_id, linux_user=EXCLUDED.linux_user,
			install_path=EXCLUDED.install_path, script_name=EXCLUDED.script_name, config_path=EXCLUDED.config_path,
			status=EXCLUDED.status, ports=EXCLUDED.ports, allowed_roots=EXCLUDED.allowed_roots, players=EXCLUDED.players,
			maintenance=EXCLUDED.maintenance, config_snapshot=EXCLUDED.config_snapshot, updated_at=EXCLUDED.updated_at`,
		i.ID, i.HostID, i.Name, i.GameID, i.LinuxUser, i.InstallPath, i.ScriptName, i.ConfigPath, string(i.Status),
		ports(i.Ports), allowedRoots(i.AllowedRoots), i.Players, i.Maintenance, strMap(i.ConfigSnapshot), i.CreatedAt, i.UpdatedAt)
	return err
}

func (s *PostgresStore) loadInstances(ctx context.Context) ([]domain.Instance, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,host_id,name,game_id,linux_user,install_path,script_name,config_path,status,ports,allowed_roots,players,maintenance,config_snapshot,created_at,updated_at FROM instances")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var instances []domain.Instance
	for rows.Next() {
		var i domain.Instance
		var status string
		if err := rows.Scan(&i.ID, &i.HostID, &i.Name, &i.GameID, &i.LinuxUser, &i.InstallPath, &i.ScriptName, &i.ConfigPath,
			&status, &i.Ports, &i.AllowedRoots, &i.Players, &i.Maintenance, &i.ConfigSnapshot, &i.CreatedAt, &i.UpdatedAt); err != nil {
			return nil, err
		}
		i.Status = domain.InstanceStatus(status)
		instances = append(instances, i)
	}
	return instances, rows.Err()
}

// --- Jobs ---

func (s *PostgresStore) CreateJob(ctx context.Context, job domain.Job) (domain.Job, error) {
	result, err := s.MemoryStore.CreateJob(ctx, job)
	if err != nil {
		return result, err
	}
	return result, s.upsertJob(ctx, result)
}

func (s *PostgresStore) UpdateJob(ctx context.Context, job domain.Job) (domain.Job, error) {
	result, err := s.MemoryStore.UpdateJob(ctx, job)
	if err != nil {
		return result, err
	}
	return result, s.upsertJob(ctx, result)
}

func (s *PostgresStore) AppendJobLog(ctx context.Context, jobID string, line domain.JobLog) error {
	if err := s.MemoryStore.AppendJobLog(ctx, jobID, line); err != nil {
		return err
	}
	job, err := s.MemoryStore.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	return s.upsertJob(ctx, job)
}

func (s *PostgresStore) upsertJob(ctx context.Context, j domain.Job) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO jobs (id,type,status,host_id,instance_id,actor_id,command,dangerous,confirmed,exit_code,started_at,completed_at,created_at,updated_at,logs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (id) DO UPDATE SET
			type=EXCLUDED.type, status=EXCLUDED.status, host_id=EXCLUDED.host_id, instance_id=EXCLUDED.instance_id,
			actor_id=EXCLUDED.actor_id, command=EXCLUDED.command, dangerous=EXCLUDED.dangerous, confirmed=EXCLUDED.confirmed,
			exit_code=EXCLUDED.exit_code, started_at=EXCLUDED.started_at, completed_at=EXCLUDED.completed_at,
			updated_at=EXCLUDED.updated_at, logs=EXCLUDED.logs`,
		j.ID, j.Type, string(j.Status), nullable(j.HostID), nullable(j.InstanceID), nullable(j.ActorID), nullable(j.Command),
		j.Dangerous, j.Confirmed, j.ExitCode, j.StartedAt, j.CompletedAt, j.CreatedAt, j.UpdatedAt, jobLogs(j.Logs))
	return err
}

func (s *PostgresStore) loadJobs(ctx context.Context) ([]domain.Job, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,type,status,host_id,instance_id,actor_id,command,dangerous,confirmed,exit_code,started_at,completed_at,created_at,updated_at,logs FROM jobs")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []domain.Job
	for rows.Next() {
		var j domain.Job
		var status string
		var hostID, instanceID, actorID, command *string
		if err := rows.Scan(&j.ID, &j.Type, &status, &hostID, &instanceID, &actorID, &command, &j.Dangerous, &j.Confirmed,
			&j.ExitCode, &j.StartedAt, &j.CompletedAt, &j.CreatedAt, &j.UpdatedAt, &j.Logs); err != nil {
			return nil, err
		}
		j.Status = domain.JobStatus(status)
		j.HostID = derefString(hostID)
		j.InstanceID = derefString(instanceID)
		j.ActorID = derefString(actorID)
		j.Command = derefString(command)
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// --- Schedules ---

func (s *PostgresStore) CreateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error) {
	result, err := s.MemoryStore.CreateSchedule(ctx, schedule)
	if err != nil {
		return result, err
	}
	return result, s.upsertSchedule(ctx, result)
}

func (s *PostgresStore) UpdateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error) {
	result, err := s.MemoryStore.UpdateSchedule(ctx, schedule)
	if err != nil {
		return result, err
	}
	return result, s.upsertSchedule(ctx, result)
}

func (s *PostgresStore) DeleteSchedule(ctx context.Context, id string) error {
	if err := s.MemoryStore.DeleteSchedule(ctx, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM schedules WHERE id=$1", id)
	return err
}

func (s *PostgresStore) upsertSchedule(ctx context.Context, sc domain.Schedule) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO schedules (id,name,action,instance_id,host_id,cron,timezone,enabled,last_run_at,next_run_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, action=EXCLUDED.action, instance_id=EXCLUDED.instance_id, host_id=EXCLUDED.host_id,
			cron=EXCLUDED.cron, timezone=EXCLUDED.timezone, enabled=EXCLUDED.enabled, last_run_at=EXCLUDED.last_run_at,
			next_run_at=EXCLUDED.next_run_at, updated_at=EXCLUDED.updated_at`,
		sc.ID, sc.Name, sc.Action, nullable(sc.InstanceID), nullable(sc.HostID), sc.Cron, sc.Timezone, sc.Enabled,
		sc.LastRunAt, sc.NextRunAt, sc.CreatedAt, sc.UpdatedAt)
	return err
}

func (s *PostgresStore) loadSchedules(ctx context.Context) ([]domain.Schedule, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,name,action,instance_id,host_id,cron,timezone,enabled,last_run_at,next_run_at,created_at,updated_at FROM schedules")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var schedules []domain.Schedule
	for rows.Next() {
		var sc domain.Schedule
		var instanceID, hostID *string
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Action, &instanceID, &hostID, &sc.Cron, &sc.Timezone, &sc.Enabled,
			&sc.LastRunAt, &sc.NextRunAt, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, err
		}
		sc.InstanceID = derefString(instanceID)
		sc.HostID = derefString(hostID)
		schedules = append(schedules, sc)
	}
	return schedules, rows.Err()
}

// --- Updates ---

func (s *PostgresStore) CreateUpdate(ctx context.Context, update domain.Update) (domain.Update, error) {
	result, err := s.MemoryStore.CreateUpdate(ctx, update)
	if err != nil {
		return result, err
	}
	return result, s.upsertUpdate(ctx, result)
}

func (s *PostgresStore) UpdateUpdate(ctx context.Context, update domain.Update) (domain.Update, error) {
	result, err := s.MemoryStore.UpdateUpdate(ctx, update)
	if err != nil {
		return result, err
	}
	return result, s.upsertUpdate(ctx, result)
}

func (s *PostgresStore) upsertUpdate(ctx context.Context, u domain.Update) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO updates (id,instance_id,game_version,lgsm_version,status,detected_at,approved_at,deferred_to,applied_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			instance_id=EXCLUDED.instance_id, game_version=EXCLUDED.game_version, lgsm_version=EXCLUDED.lgsm_version,
			status=EXCLUDED.status, detected_at=EXCLUDED.detected_at, approved_at=EXCLUDED.approved_at,
			deferred_to=EXCLUDED.deferred_to, applied_at=EXCLUDED.applied_at`,
		u.ID, u.InstanceID, nullable(u.GameVersion), nullable(u.LGSMVersion), u.Status, u.DetectedAt, u.ApprovedAt, u.DeferredTo, u.AppliedAt)
	return err
}

func (s *PostgresStore) loadUpdates(ctx context.Context) ([]domain.Update, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,instance_id,game_version,lgsm_version,status,detected_at,approved_at,deferred_to,applied_at FROM updates")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var updates []domain.Update
	for rows.Next() {
		var u domain.Update
		var gameVersion, lgsmVersion *string
		if err := rows.Scan(&u.ID, &u.InstanceID, &gameVersion, &lgsmVersion, &u.Status, &u.DetectedAt, &u.ApprovedAt, &u.DeferredTo, &u.AppliedAt); err != nil {
			return nil, err
		}
		u.GameVersion = derefString(gameVersion)
		u.LGSMVersion = derefString(lgsmVersion)
		updates = append(updates, u)
	}
	return updates, rows.Err()
}

// --- Notification channels ---

func (s *PostgresStore) CreateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error) {
	result, err := s.MemoryStore.CreateNotificationChannel(ctx, channel)
	if err != nil {
		return result, err
	}
	return result, s.upsertChannel(ctx, result)
}

func (s *PostgresStore) UpdateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error) {
	result, err := s.MemoryStore.UpdateNotificationChannel(ctx, channel)
	if err != nil {
		return result, err
	}
	return result, s.upsertChannel(ctx, result)
}

func (s *PostgresStore) DeleteNotificationChannel(ctx context.Context, id string) error {
	if err := s.MemoryStore.DeleteNotificationChannel(ctx, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM notification_channels WHERE id=$1", id)
	return err
}

func (s *PostgresStore) upsertChannel(ctx context.Context, c domain.NotificationChannel) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_channels (id,name,type,enabled,severity,filters,config,secret,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, type=EXCLUDED.type, enabled=EXCLUDED.enabled, severity=EXCLUDED.severity,
			filters=EXCLUDED.filters, config=EXCLUDED.config, secret=EXCLUDED.secret, updated_at=EXCLUDED.updated_at`,
		c.ID, c.Name, c.Type, c.Enabled, string(c.Severity), strMap(c.Filters), strMap(c.Config), nullable(c.Secret), c.CreatedAt, c.UpdatedAt)
	return err
}

func (s *PostgresStore) loadChannels(ctx context.Context) ([]domain.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,name,type,enabled,severity,filters,config,secret,created_at,updated_at FROM notification_channels")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var channels []domain.NotificationChannel
	for rows.Next() {
		var c domain.NotificationChannel
		var severity string
		var secret *string
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Enabled, &severity, &c.Filters, &c.Config, &secret, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Severity = domain.Severity(severity)
		c.Secret = derefString(secret)
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

// --- Notifications ---

func (s *PostgresStore) CreateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error) {
	result, err := s.MemoryStore.CreateNotification(ctx, notification)
	if err != nil {
		return result, err
	}
	return result, s.upsertNotification(ctx, result)
}

func (s *PostgresStore) UpdateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error) {
	result, err := s.MemoryStore.UpdateNotification(ctx, notification)
	if err != nil {
		return result, err
	}
	return result, s.upsertNotification(ctx, result)
}

func (s *PostgresStore) upsertNotification(ctx context.Context, n domain.Notification) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notifications (id,type,severity,title,body,host_id,instance_id,read,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			type=EXCLUDED.type, severity=EXCLUDED.severity, title=EXCLUDED.title, body=EXCLUDED.body,
			host_id=EXCLUDED.host_id, instance_id=EXCLUDED.instance_id, read=EXCLUDED.read`,
		n.ID, n.Type, string(n.Severity), n.Title, n.Body, nullable(n.HostID), nullable(n.InstanceID), n.Read, n.CreatedAt)
	return err
}

func (s *PostgresStore) loadNotifications(ctx context.Context) ([]domain.Notification, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,type,severity,title,body,host_id,instance_id,read,created_at FROM notifications")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notifications []domain.Notification
	for rows.Next() {
		var n domain.Notification
		var severity string
		var hostID, instanceID *string
		if err := rows.Scan(&n.ID, &n.Type, &severity, &n.Title, &n.Body, &hostID, &instanceID, &n.Read, &n.CreatedAt); err != nil {
			return nil, err
		}
		n.Severity = domain.Severity(severity)
		n.HostID = derefString(hostID)
		n.InstanceID = derefString(instanceID)
		notifications = append(notifications, n)
	}
	return notifications, rows.Err()
}

// --- Audit ---

func (s *PostgresStore) CreateAuditEvent(ctx context.Context, event domain.AuditEvent) (domain.AuditEvent, error) {
	result, err := s.MemoryStore.CreateAuditEvent(ctx, event)
	if err != nil {
		return result, err
	}
	if err := s.upsertAudit(ctx, result); err != nil {
		return result, err
	}
	if s.auditRetention > 0 {
		_, _ = s.pool.Exec(ctx, "DELETE FROM audit_events WHERE id IN (SELECT id FROM audit_events ORDER BY created_at DESC OFFSET $1)", s.auditRetention)
	}
	return result, nil
}

func (s *PostgresStore) upsertAudit(ctx context.Context, a domain.AuditEvent) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_events (id,actor_id,action,target_type,target_id,ip,metadata,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO NOTHING`,
		a.ID, nullable(a.ActorID), a.Action, a.TargetType, nullable(a.TargetID), nullable(a.IP), anyMap(a.Metadata), a.CreatedAt)
	return err
}

func (s *PostgresStore) loadAudit(ctx context.Context) ([]domain.AuditEvent, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,actor_id,action,target_type,target_id,ip,metadata,created_at FROM audit_events")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []domain.AuditEvent
	for rows.Next() {
		var a domain.AuditEvent
		var actorID, targetID, ip *string
		if err := rows.Scan(&a.ID, &actorID, &a.Action, &a.TargetType, &targetID, &ip, &a.Metadata, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.ActorID = derefString(actorID)
		a.TargetID = derefString(targetID)
		a.IP = derefString(ip)
		events = append(events, a)
	}
	return events, rows.Err()
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// The jsonb columns are NOT NULL, but pgx encodes a nil Go map/slice as SQL
// NULL. These helpers coalesce nils to empty containers so an absent value is
// stored as an empty object/array instead.
func jobLogs(logs []domain.JobLog) []domain.JobLog {
	if logs == nil {
		return []domain.JobLog{}
	}
	return logs
}

func strMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

func anyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func ports(p []domain.Port) []domain.Port {
	if p == nil {
		return []domain.Port{}
	}
	return p
}

func allowedRoots(r []domain.AllowedRoot) []domain.AllowedRoot {
	if r == nil {
		return []domain.AllowedRoot{}
	}
	return r
}
