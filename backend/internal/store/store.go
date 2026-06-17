package store

import (
	"context"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type Store interface {
	Close() error

	// SetRetention caps retained job log lines per job and total audit events.
	// A value <= 0 disables the cap for that category.
	SetRetention(jobLogRetention, auditRetention int)

	SetupComplete(ctx context.Context) (bool, error)
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	UpdateUser(ctx context.Context, user domain.User) (domain.User, error)
	DeleteUser(ctx context.Context, id string) error
	GetUser(ctx context.Context, id string) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	ListUsers(ctx context.Context) ([]domain.User, error)

	CreateSession(ctx context.Context, session domain.Session) (domain.Session, error)
	GetSession(ctx context.Context, token string) (domain.Session, error)
	DeleteSession(ctx context.Context, token string) error
	// PurgeExpiredSessions removes sessions past their expiry and returns the
	// number deleted. Called periodically to bound session memory.
	PurgeExpiredSessions(ctx context.Context) (int, error)

	CreateHost(ctx context.Context, host domain.Host) (domain.Host, error)
	UpdateHost(ctx context.Context, host domain.Host) (domain.Host, error)
	DeleteHost(ctx context.Context, id string) error
	GetHost(ctx context.Context, id string) (domain.Host, error)
	ListHosts(ctx context.Context) ([]domain.Host, error)

	ListGames(ctx context.Context) ([]domain.Game, error)
	CreateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error)
	UpdateInstance(ctx context.Context, instance domain.Instance) (domain.Instance, error)
	GetInstance(ctx context.Context, id string) (domain.Instance, error)
	ListInstances(ctx context.Context) ([]domain.Instance, error)

	CreateJob(ctx context.Context, job domain.Job) (domain.Job, error)
	UpdateJob(ctx context.Context, job domain.Job) (domain.Job, error)
	AppendJobLog(ctx context.Context, jobID string, line domain.JobLog) error
	GetJob(ctx context.Context, id string) (domain.Job, error)
	ListJobs(ctx context.Context) ([]domain.Job, error)

	CreateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error)
	UpdateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error)
	DeleteSchedule(ctx context.Context, id string) error
	GetSchedule(ctx context.Context, id string) (domain.Schedule, error)
	ListSchedules(ctx context.Context) ([]domain.Schedule, error)
	CreateUpdate(ctx context.Context, update domain.Update) (domain.Update, error)
	UpdateUpdate(ctx context.Context, update domain.Update) (domain.Update, error)
	GetUpdate(ctx context.Context, id string) (domain.Update, error)
	ListUpdates(ctx context.Context) ([]domain.Update, error)
	CreateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error)
	UpdateNotificationChannel(ctx context.Context, channel domain.NotificationChannel) (domain.NotificationChannel, error)
	DeleteNotificationChannel(ctx context.Context, id string) error
	GetNotificationChannel(ctx context.Context, id string) (domain.NotificationChannel, error)
	ListNotificationChannels(ctx context.Context) ([]domain.NotificationChannel, error)
	CreateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error)
	UpdateNotification(ctx context.Context, notification domain.Notification) (domain.Notification, error)
	GetNotification(ctx context.Context, id string) (domain.Notification, error)
	ListNotifications(ctx context.Context) ([]domain.Notification, error)
	CreateAuditEvent(ctx context.Context, event domain.AuditEvent) (domain.AuditEvent, error)
	ListAuditEvents(ctx context.Context) ([]domain.AuditEvent, error)
	Snapshot(ctx context.Context) (domain.DashboardSnapshot, error)
}
