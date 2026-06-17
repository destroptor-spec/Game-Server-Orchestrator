package schedule

import (
	"context"
	"log/slog"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

// systemActor is the implicit operator for schedule-triggered jobs.
var systemActor = domain.User{ID: "system", Name: "Scheduler", Email: "scheduler@lgsm-gui", Role: domain.RoleAdmin}

// maintenanceActions are gated by an instance maintenance window when one is set.
var maintenanceActions = map[string]bool{
	"update": true, "force-update": true, "validate": true, "restart": true, "backup": true,
}

// Store is the persistence surface the scheduler needs.
type Store interface {
	ListSchedules(ctx context.Context) ([]domain.Schedule, error)
	UpdateSchedule(ctx context.Context, schedule domain.Schedule) (domain.Schedule, error)
	GetInstance(ctx context.Context, id string) (domain.Instance, error)
	GetHost(ctx context.Context, id string) (domain.Host, error)
}

// Enqueuer enqueues the jobs that due schedules trigger.
type Enqueuer interface {
	EnqueueInstanceAction(ctx context.Context, actor domain.User, instance domain.Instance, action string, confirmed bool) (domain.Job, error)
	EnqueueHostAction(ctx context.Context, actor domain.User, host domain.Host, action string) (domain.Job, error)
}

// Scheduler reconciles stored schedules on a fixed interval.
type Scheduler struct {
	store    Store
	jobs     Enqueuer
	logger   *slog.Logger
	interval time.Duration
	now      func() time.Time
}

func NewScheduler(store Store, jobs Enqueuer, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		store:    store,
		jobs:     jobs,
		logger:   logger,
		interval: 30 * time.Second,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// Run reconciles immediately and then every interval until ctx is canceled.
func (s *Scheduler) Run(ctx context.Context) {
	s.Tick(ctx)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

// Tick evaluates all schedules once. It is exported so it can be driven
// deterministically in tests.
func (s *Scheduler) Tick(ctx context.Context) {
	schedules, err := s.store.ListSchedules(ctx)
	if err != nil {
		s.logger.Warn("scheduler: list schedules failed", "error", err)
		return
	}
	for _, schedule := range schedules {
		s.evaluate(ctx, schedule)
	}
}

func (s *Scheduler) evaluate(ctx context.Context, schedule domain.Schedule) {
	if !schedule.Enabled {
		return
	}
	cron, err := Parse(schedule.Cron)
	if err != nil {
		s.logger.Warn("scheduler: invalid cron", "schedule", schedule.ID, "cron", schedule.Cron, "error", err)
		return
	}
	loc := loadLocation(schedule.Timezone)
	now := s.now().In(loc)

	// First sighting: arm NextRunAt without firing, so newly created schedules
	// do not run instantly.
	if schedule.NextRunAt == nil {
		next, err := cron.Next(now)
		if err != nil {
			return
		}
		schedule.NextRunAt = ptr(next.UTC())
		s.persist(ctx, schedule)
		return
	}

	if now.Before(schedule.NextRunAt.In(loc)) {
		return
	}

	if s.allowed(ctx, schedule, now) {
		s.fire(ctx, schedule)
		schedule.LastRunAt = ptr(s.now().UTC())
	}
	if next, err := cron.Next(now); err == nil {
		schedule.NextRunAt = ptr(next.UTC())
	}
	s.persist(ctx, schedule)
}

// allowed applies the instance maintenance window to maintenance-class actions.
func (s *Scheduler) allowed(ctx context.Context, schedule domain.Schedule, now time.Time) bool {
	if schedule.InstanceID == "" || !maintenanceActions[schedule.Action] {
		return true
	}
	instance, err := s.store.GetInstance(ctx, schedule.InstanceID)
	if err != nil {
		return true
	}
	if instance.Maintenance.Mode != "window" {
		return true
	}
	within, configured := WithinWindow(instance.Maintenance.Window, now)
	if configured && !within {
		s.logger.Info("scheduler: deferring action outside maintenance window",
			"schedule", schedule.ID, "action", schedule.Action, "window", instance.Maintenance.Window)
		return false
	}
	return true
}

func (s *Scheduler) fire(ctx context.Context, schedule domain.Schedule) {
	switch {
	case schedule.InstanceID != "":
		instance, err := s.store.GetInstance(ctx, schedule.InstanceID)
		if err != nil {
			s.logger.Warn("scheduler: instance lookup failed", "schedule", schedule.ID, "error", err)
			return
		}
		if _, err := s.jobs.EnqueueInstanceAction(ctx, systemActor, instance, schedule.Action, true); err != nil {
			s.logger.Warn("scheduler: enqueue instance action failed", "schedule", schedule.ID, "error", err)
		}
	case schedule.HostID != "":
		host, err := s.store.GetHost(ctx, schedule.HostID)
		if err != nil {
			s.logger.Warn("scheduler: host lookup failed", "schedule", schedule.ID, "error", err)
			return
		}
		if _, err := s.jobs.EnqueueHostAction(ctx, systemActor, host, schedule.Action); err != nil {
			s.logger.Warn("scheduler: enqueue host action failed", "schedule", schedule.ID, "error", err)
		}
	default:
		s.logger.Warn("scheduler: schedule has no target", "schedule", schedule.ID)
	}
}

func (s *Scheduler) persist(ctx context.Context, schedule domain.Schedule) {
	schedule.UpdatedAt = s.now().UTC()
	if _, err := s.store.UpdateSchedule(ctx, schedule); err != nil {
		s.logger.Warn("scheduler: persist schedule failed", "schedule", schedule.ID, "error", err)
	}
}

func loadLocation(name string) *time.Location {
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

func ptr(t time.Time) *time.Time { return &t }
