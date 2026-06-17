package domain

import "time"

type Role string

const (
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"
)

type HealthState string

const (
	HealthUnknown   HealthState = "unknown"
	HealthHealthy   HealthState = "healthy"
	HealthDegraded  HealthState = "degraded"
	HealthUnhealthy HealthState = "unhealthy"
)

type InstanceStatus string

const (
	InstanceUnknown  InstanceStatus = "unknown"
	InstanceOnline   InstanceStatus = "online"
	InstanceOffline  InstanceStatus = "offline"
	InstanceStarting InstanceStatus = "starting"
	InstanceStopping InstanceStatus = "stopping"
	InstanceUpdating InstanceStatus = "updating"
)

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobSucceeded JobStatus = "succeeded"
	JobFailed    JobStatus = "failed"
	JobCanceled  JobStatus = "canceled"
)

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Role         Role      `json:"role"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Session struct {
	Token     string    `json:"-"`
	UserID    string    `json:"userId"`
	CSRFToken string    `json:"csrfToken"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type Host struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Address       string            `json:"address"`
	SSHPort       int               `json:"sshPort"`
	Username      string            `json:"username"`
	AccessMode    string            `json:"accessMode"`
	CredentialRef string            `json:"credentialRef,omitempty"`
	Labels        map[string]string `json:"labels"`
	Health        HealthState       `json:"health"`
	OS            string            `json:"os,omitempty"`
	Kernel        string            `json:"kernel,omitempty"`
	DiskFreeGB    int               `json:"diskFreeGb"`
	CPUPercent    int               `json:"cpuPercent"`
	MemoryPercent int               `json:"memoryPercent"`
	LastCheckedAt *time.Time        `json:"lastCheckedAt,omitempty"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

type Game struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	ScriptName  string   `json:"scriptName"`
	SteamAppID  string   `json:"steamAppId,omitempty"`
	DefaultPort int      `json:"defaultPort"`
	Tags        []string `json:"tags"`
}

type Instance struct {
	ID             string            `json:"id"`
	HostID         string            `json:"hostId"`
	Name           string            `json:"name"`
	GameID         string            `json:"gameId"`
	LinuxUser      string            `json:"linuxUser"`
	InstallPath    string            `json:"installPath"`
	ScriptName     string            `json:"scriptName"`
	ConfigPath     string            `json:"configPath"`
	Status         InstanceStatus    `json:"status"`
	Ports          []Port            `json:"ports"`
	AllowedRoots   []AllowedRoot     `json:"allowedRoots"`
	Players        PlayerState       `json:"players"`
	Maintenance    MaintenancePolicy `json:"maintenance"`
	ConfigSnapshot map[string]string `json:"configSnapshot,omitempty"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

type Port struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Number   int    `json:"number"`
}

type AllowedRoot struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly"`
}

type PlayerState struct {
	Online int `json:"online"`
	Max    int `json:"max"`
}

type MaintenancePolicy struct {
	Mode      string `json:"mode"`
	Window    string `json:"window"`
	Timezone  string `json:"timezone"`
	AutoApply bool   `json:"autoApply"`
}

type Job struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Status      JobStatus  `json:"status"`
	HostID      string     `json:"hostId,omitempty"`
	InstanceID  string     `json:"instanceId,omitempty"`
	ActorID     string     `json:"actorId,omitempty"`
	Command     string     `json:"command,omitempty"`
	Dangerous   bool       `json:"dangerous"`
	Confirmed   bool       `json:"confirmed"`
	ExitCode    *int       `json:"exitCode,omitempty"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Logs        []JobLog   `json:"logs,omitempty"`
}

type JobLog struct {
	At     time.Time `json:"at"`
	Stream string    `json:"stream"`
	Line   string    `json:"line"`
}

type Schedule struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Action     string     `json:"action"`
	InstanceID string     `json:"instanceId,omitempty"`
	HostID     string     `json:"hostId,omitempty"`
	Cron       string     `json:"cron"`
	Timezone   string     `json:"timezone"`
	Enabled    bool       `json:"enabled"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt  *time.Time `json:"nextRunAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

type Update struct {
	ID          string     `json:"id"`
	InstanceID  string     `json:"instanceId"`
	GameVersion string     `json:"gameVersion,omitempty"`
	LGSMVersion string     `json:"lgsmVersion,omitempty"`
	Status      string     `json:"status"`
	DetectedAt  time.Time  `json:"detectedAt"`
	ApprovedAt  *time.Time `json:"approvedAt,omitempty"`
	DeferredTo  *time.Time `json:"deferredTo,omitempty"`
	AppliedAt   *time.Time `json:"appliedAt,omitempty"`
}

type NotificationChannel struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Enabled  bool              `json:"enabled"`
	Severity Severity          `json:"severity"`
	Filters  map[string]string `json:"filters,omitempty"`
	// Config holds non-secret delivery settings (e.g. smtp host/port/from/to,
	// telegram chatId). Secret holds the single sensitive credential for the
	// channel (webhook URL, bot token, or SMTP password) encrypted at rest.
	Config    map[string]string `json:"config,omitempty"`
	Secret    string            `json:"secret,omitempty"`
	SecretSet bool              `json:"secretSet"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// Redacted returns a copy safe to serialize to API clients: the encrypted
// secret is removed and replaced with a boolean indicating whether one is set.
func (c NotificationChannel) Redacted() NotificationChannel {
	c.SecretSet = c.Secret != ""
	c.Secret = ""
	return c
}

type Notification struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Severity   Severity  `json:"severity"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	HostID     string    `json:"hostId,omitempty"`
	InstanceID string    `json:"instanceId,omitempty"`
	Read       bool      `json:"read"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AuditEvent struct {
	ID         string         `json:"id"`
	ActorID    string         `json:"actorId,omitempty"`
	Action     string         `json:"action"`
	TargetType string         `json:"targetType"`
	TargetID   string         `json:"targetId,omitempty"`
	IP         string         `json:"ip,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
}

type FileEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Type     string    `json:"type"`
	Size     int64     `json:"size"`
	Mode     string    `json:"mode"`
	Owner    string    `json:"owner"`
	Group    string    `json:"group"`
	Modified time.Time `json:"modified"`
	ReadOnly bool      `json:"readOnly"`
}

type DashboardSnapshot struct {
	Users                []User                `json:"users"`
	Hosts                []Host                `json:"hosts"`
	Games                []Game                `json:"games"`
	Instances            []Instance            `json:"instances"`
	Jobs                 []Job                 `json:"jobs"`
	Schedules            []Schedule            `json:"schedules"`
	Updates              []Update              `json:"updates"`
	NotificationChannels []NotificationChannel `json:"notificationChannels"`
	Notifications        []Notification        `json:"notifications"`
	Audit                []AuditEvent          `json:"audit"`
}
