package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
	"github.com/lgsm-gui/control-plane/backend/internal/ids"
	"github.com/lgsm-gui/control-plane/backend/internal/lgsm"
	"github.com/lgsm-gui/control-plane/backend/internal/store"
)

// ErrJobNotRunning is returned when a cancellation targets a job that has
// already reached a terminal state.
var ErrJobNotRunning = errors.New("job is not queued or running")

const defaultHostConcurrency = 2

// Emitter publishes notifications produced by job lifecycle events.
type Emitter interface {
	Emit(ctx context.Context, n domain.Notification) (domain.Notification, error)
}

type Runner struct {
	store           store.Store
	executor        lgsm.Executor
	logger          *slog.Logger
	hostConcurrency int
	emitter         Emitter

	mu       sync.Mutex
	cancels  map[string]context.CancelFunc
	hostSems map[string]chan struct{}
}

// SetEmitter wires a notification emitter that fires on job failure.
func (r *Runner) SetEmitter(e Emitter) { r.emitter = e }

func NewRunner(store store.Store, executor lgsm.Executor, logger *slog.Logger) *Runner {
	return NewRunnerWithConcurrency(store, executor, logger, defaultHostConcurrency)
}

func NewRunnerWithConcurrency(store store.Store, executor lgsm.Executor, logger *slog.Logger, hostConcurrency int) *Runner {
	if hostConcurrency < 1 {
		hostConcurrency = defaultHostConcurrency
	}
	return &Runner{
		store:           store,
		executor:        executor,
		logger:          logger,
		hostConcurrency: hostConcurrency,
		cancels:         map[string]context.CancelFunc{},
		hostSems:        map[string]chan struct{}{},
	}
}

func (r *Runner) EnqueueInstanceAction(ctx context.Context, actor domain.User, instance domain.Instance, action string, confirmed bool) (domain.Job, error) {
	spec, err := lgsm.ValidateAction(action, actor.Role, confirmed)
	if err != nil {
		return domain.Job{}, err
	}
	command, err := lgsm.BuildScriptCommand(instance.InstallPath, instance.ScriptName, spec.Action)
	if err != nil {
		return domain.Job{}, err
	}
	now := time.Now().UTC()
	job := domain.Job{
		ID: ids.New("job"), Type: action, Status: domain.JobQueued, HostID: instance.HostID, InstanceID: instance.ID,
		ActorID: actor.ID, Command: command, Dangerous: spec.Dangerous, Confirmed: confirmed,
		CreatedAt: now, UpdatedAt: now,
	}
	job, err = r.store.CreateJob(ctx, job)
	if err != nil {
		return domain.Job{}, err
	}
	r.writeAudit(ctx, actor.ID, "job.queued", "instance", instance.ID, map[string]any{"action": action, "dangerous": spec.Dangerous})
	r.dispatch(job)
	return job, nil
}

func (r *Runner) EnqueueHostAction(ctx context.Context, actor domain.User, host domain.Host, action string) (domain.Job, error) {
	now := time.Now().UTC()
	command, err := hostActionCommand(action)
	if err != nil {
		return domain.Job{}, err
	}
	job := domain.Job{
		ID: ids.New("job"), Type: action, Status: domain.JobQueued, HostID: host.ID, ActorID: actor.ID,
		Command: command, CreatedAt: now, UpdatedAt: now,
	}
	job, err = r.store.CreateJob(ctx, job)
	if err != nil {
		return domain.Job{}, err
	}
	r.writeAudit(ctx, actor.ID, "job.queued", "host", host.ID, map[string]any{"action": action})
	r.dispatch(job)
	return job, nil
}

func (r *Runner) EnqueueRawCommand(ctx context.Context, actor domain.User, hostID, instanceID, jobType, command string, dangerous bool, confirmed bool) (domain.Job, error) {
	if dangerous && !confirmed {
		return domain.Job{}, lgsm.ErrConfirmationNeeded
	}
	now := time.Now().UTC()
	job := domain.Job{
		ID: ids.New("job"), Type: jobType, Status: domain.JobQueued, HostID: hostID, InstanceID: instanceID,
		ActorID: actor.ID, Command: command, Dangerous: dangerous, Confirmed: confirmed,
		CreatedAt: now, UpdatedAt: now,
	}
	job, err := r.store.CreateJob(ctx, job)
	if err != nil {
		return domain.Job{}, err
	}
	targetType := "host"
	targetID := hostID
	if instanceID != "" {
		targetType = "instance"
		targetID = instanceID
	}
	r.writeAudit(ctx, actor.ID, "job.queued", targetType, targetID, map[string]any{"type": jobType, "dangerous": dangerous})
	r.dispatch(job)
	return job, nil
}

func hostActionCommand(action string) (string, error) {
	switch action {
	case "test-ssh":
		return "set -e; echo lgsm-gui-ssh-ok; uname -srm; id; command -v bash; command -v tmux || true; command -v curl || command -v wget || true; df -BG /home | tail -1", nil
	case "scan-lgsm":
		return "find /home -maxdepth 3 -type f -perm -111 -name '*server' -print 2>/dev/null | head -200", nil
	default:
		return "", lgsm.ErrUnknownCommand
	}
}

// dispatch registers a cancellable context for the job and starts its worker
// goroutine. Registration happens before the goroutine starts so a cancellation
// arriving immediately after enqueue is never missed.
func (r *Runner) dispatch(job domain.Job) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	r.register(job.ID, cancel)
	go r.run(ctx, cancel, job.ID)
}

// Cancel stops a queued or running job. Queued jobs never reach the executor;
// running jobs have their command context canceled, which signals the remote
// process to terminate.
func (r *Runner) Cancel(ctx context.Context, actor domain.User, jobID string) (domain.Job, error) {
	job, err := r.store.GetJob(ctx, jobID)
	if err != nil {
		return domain.Job{}, err
	}
	if job.Status != domain.JobQueued && job.Status != domain.JobRunning {
		return domain.Job{}, ErrJobNotRunning
	}
	r.mu.Lock()
	cancel := r.cancels[jobID]
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	now := time.Now().UTC()
	job.Status = domain.JobCanceled
	job.CompletedAt = &now
	job.UpdatedAt = now
	_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: now, Stream: "stderr", Line: "job canceled by " + actor.Email})
	updated, err := r.store.UpdateJob(ctx, job)
	if err != nil {
		return domain.Job{}, err
	}
	r.writeAudit(ctx, actor.ID, "job.cancel", "job", job.ID, nil)
	return updated, nil
}

func (r *Runner) register(jobID string, cancel context.CancelFunc) {
	r.mu.Lock()
	r.cancels[jobID] = cancel
	r.mu.Unlock()
}

func (r *Runner) unregister(jobID string) {
	r.mu.Lock()
	delete(r.cancels, jobID)
	r.mu.Unlock()
}

// hostSem returns the per-host concurrency semaphore, creating it on first use.
func (r *Runner) hostSem(hostID string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	sem, ok := r.hostSems[hostID]
	if !ok {
		sem = make(chan struct{}, r.hostConcurrency)
		r.hostSems[hostID] = sem
	}
	return sem
}

func (r *Runner) run(ctx context.Context, cancel context.CancelFunc, jobID string) {
	defer cancel()
	defer r.unregister(jobID)

	job, err := r.store.GetJob(ctx, jobID)
	if err != nil {
		r.logger.Warn("job disappeared before execution", "job_id", jobID, "error", err)
		return
	}

	// Respect the per-host concurrency limit; the job stays queued until a slot
	// frees up, and a cancellation while waiting skips execution entirely.
	if job.HostID != "" {
		sem := r.hostSem(job.HostID)
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-ctx.Done():
			r.finishCanceled(jobID)
			return
		}
	}
	if ctx.Err() != nil {
		r.finishCanceled(jobID)
		return
	}

	host := domain.Host{}
	if job.HostID != "" {
		host, _ = r.store.GetHost(ctx, job.HostID)
	}

	started := time.Now().UTC()
	job.Status = domain.JobRunning
	job.StartedAt = &started
	job.UpdatedAt = started
	if updated, err := r.store.UpdateJob(ctx, job); err == nil {
		job = updated
	}
	_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: started, Stream: "stdout", Line: "queued command accepted by LGSM GUI runner"})

	result, execErr := r.executor.Run(ctx, lgsm.CommandRequest{
		Host: host, User: host.Username, Command: job.Command, Timeout: 30 * time.Minute,
	})
	for _, line := range strings.Split(strings.TrimSpace(result.Stdout), "\n") {
		if line != "" {
			_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: time.Now().UTC(), Stream: "stdout", Line: line})
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(result.Stderr), "\n") {
		if line != "" {
			_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: time.Now().UTC(), Stream: "stderr", Line: line})
		}
	}

	completed := time.Now().UTC()
	exitCode := result.ExitCode
	job.CompletedAt = &completed
	job.ExitCode = &exitCode
	job.UpdatedAt = completed
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		job.Status = domain.JobCanceled
		_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: completed, Stream: "stderr", Line: "job canceled"})
	case execErr != nil || result.ExitCode != 0:
		job.Status = domain.JobFailed
		if execErr != nil {
			_ = r.store.AppendJobLog(ctx, job.ID, domain.JobLog{At: completed, Stream: "stderr", Line: execErr.Error()})
		}
	default:
		job.Status = domain.JobSucceeded
	}
	_, _ = r.store.UpdateJob(ctx, job)

	if job.Status == domain.JobSucceeded && job.InstanceID != "" {
		r.reconcileInstanceStatus(job)
	}
	if job.Status == domain.JobFailed && r.emitter != nil {
		r.emitJobFailure(job)
	}
}

// reconcileInstanceStatus reflects the result of a successful lifecycle action
// back onto the instance so the dashboard mirrors reality instead of staying on
// its seeded/last-known status.
func (r *Runner) reconcileInstanceStatus(job domain.Job) {
	status, ok := instanceStatusForAction(job.Type)
	if !ok {
		return
	}
	ctx := context.Background()
	instance, err := r.store.GetInstance(ctx, job.InstanceID)
	if err != nil || instance.Status == status {
		return
	}
	instance.Status = status
	instance.UpdatedAt = time.Now().UTC()
	_, _ = r.store.UpdateInstance(ctx, instance)
}

func instanceStatusForAction(action string) (domain.InstanceStatus, bool) {
	switch action {
	case "start", "restart", "monitor":
		return domain.InstanceOnline, true
	case "stop":
		return domain.InstanceOffline, true
	default:
		return "", false
	}
}

func (r *Runner) emitJobFailure(job domain.Job) {
	body := "Command exited with a non-zero status."
	if job.ExitCode != nil {
		body = "Command exited with status " + strconv.Itoa(*job.ExitCode) + "."
	}
	_, _ = r.emitter.Emit(context.Background(), domain.Notification{
		ID:         ids.New("note"),
		Type:       "job_failed",
		Severity:   domain.SeverityWarning,
		Title:      "Job failed: " + job.Type,
		Body:       body,
		HostID:     job.HostID,
		InstanceID: job.InstanceID,
		CreatedAt:  time.Now().UTC(),
	})
}

// finishCanceled records a terminal canceled state for a job that was stopped
// before (or instead of) execution.
func (r *Runner) finishCanceled(jobID string) {
	ctx := context.Background()
	job, err := r.store.GetJob(ctx, jobID)
	if err != nil {
		return
	}
	if job.Status == domain.JobSucceeded || job.Status == domain.JobFailed {
		return
	}
	now := time.Now().UTC()
	job.Status = domain.JobCanceled
	if job.CompletedAt == nil {
		job.CompletedAt = &now
	}
	job.UpdatedAt = now
	_, _ = r.store.UpdateJob(ctx, job)
}

func (r *Runner) writeAudit(ctx context.Context, actorID, action, targetType, targetID string, metadata map[string]any) {
	_, _ = r.store.CreateAuditEvent(ctx, domain.AuditEvent{
		ID: ids.New("audit"), ActorID: actorID, Action: action, TargetType: targetType,
		TargetID: targetID, Metadata: metadata, CreatedAt: time.Now().UTC(),
	})
}
