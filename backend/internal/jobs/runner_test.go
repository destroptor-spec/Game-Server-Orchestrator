package jobs

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
	"github.com/lgsm-gui/control-plane/backend/internal/lgsm"
	"github.com/lgsm-gui/control-plane/backend/internal/store"
)

// gateExecutor blocks each command until proceed is closed (or the context is
// canceled), recording how many commands run concurrently.
type gateExecutor struct {
	enter   chan struct{}
	proceed chan struct{}

	mu         sync.Mutex
	running    int
	maxRunning int
}

func (e *gateExecutor) Run(ctx context.Context, _ lgsm.CommandRequest) (lgsm.CommandResult, error) {
	e.mu.Lock()
	e.running++
	if e.running > e.maxRunning {
		e.maxRunning = e.running
	}
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.running--
		e.mu.Unlock()
	}()

	e.enter <- struct{}{}
	select {
	case <-ctx.Done():
		return lgsm.CommandResult{ExitCode: 124}, ctx.Err()
	case <-e.proceed:
		return lgsm.CommandResult{ExitCode: 0, Stdout: "ok"}, nil
	}
}

func (e *gateExecutor) max() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.maxRunning
}

func testRunner(t *testing.T, exec lgsm.Executor, concurrency int) (*Runner, store.Store) {
	t.Helper()
	mem := store.NewMemoryStore()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRunnerWithConcurrency(mem, exec, logger, concurrency), mem
}

var testActor = domain.User{ID: "u1", Email: "admin@test.local", Role: domain.RoleAdmin}

func waitForStatus(t *testing.T, st store.Store, jobID string, want domain.JobStatus) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		job, err := st.GetJob(context.Background(), jobID)
		if err == nil && job.Status == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach status %q in time", jobID, want)
}

func TestCancelRunningJob(t *testing.T) {
	exec := &gateExecutor{enter: make(chan struct{}, 8), proceed: make(chan struct{})}
	runner, st := testRunner(t, exec, 2)
	ctx := context.Background()

	job, err := runner.EnqueueRawCommand(ctx, testActor, "host-1", "", "test", "sleep 99", false, false)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	<-exec.enter // command reached the executor
	waitForStatus(t, st, job.ID, domain.JobRunning)

	canceled, err := runner.Cancel(ctx, testActor, job.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if canceled.Status != domain.JobCanceled {
		t.Fatalf("cancel returned status %q, want canceled", canceled.Status)
	}
	waitForStatus(t, st, job.ID, domain.JobCanceled)
}

func TestCancelTerminalJobRejected(t *testing.T) {
	exec := &gateExecutor{enter: make(chan struct{}, 8), proceed: make(chan struct{})}
	close(exec.proceed) // commands complete immediately
	runner, st := testRunner(t, exec, 2)
	ctx := context.Background()

	job, err := runner.EnqueueRawCommand(ctx, testActor, "host-1", "", "test", "echo hi", false, false)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	waitForStatus(t, st, job.ID, domain.JobSucceeded)

	if _, err := runner.Cancel(ctx, testActor, job.ID); err != ErrJobNotRunning {
		t.Fatalf("expected ErrJobNotRunning, got %v", err)
	}
}

func TestPerHostConcurrencyLimit(t *testing.T) {
	exec := &gateExecutor{enter: make(chan struct{}, 16), proceed: make(chan struct{})}
	runner, st := testRunner(t, exec, 2)
	ctx := context.Background()

	for i := 0; i < 4; i++ {
		if _, err := runner.EnqueueRawCommand(ctx, testActor, "host-1", "", "test", "cmd", false, false); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}

	// Exactly the limit (2) should start.
	for i := 0; i < 2; i++ {
		select {
		case <-exec.enter:
		case <-time.After(2 * time.Second):
			t.Fatalf("expected command %d to start", i+1)
		}
	}
	// A third must be held back by the per-host semaphore.
	select {
	case <-exec.enter:
		t.Fatal("third command started; concurrency limit not enforced")
	case <-time.After(200 * time.Millisecond):
	}

	close(exec.proceed) // release everything
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		jobsList, _ := st.ListJobs(ctx)
		done := 0
		for _, j := range jobsList {
			if j.Status == domain.JobSucceeded || j.Status == domain.JobFailed || j.Status == domain.JobCanceled {
				done++
			}
		}
		if done == 4 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if m := exec.max(); m > 2 {
		t.Fatalf("max concurrent commands = %d, want <= 2", m)
	}
}

func TestInstanceStatusReconciledOnSuccess(t *testing.T) {
	exec := &gateExecutor{enter: make(chan struct{}, 8), proceed: make(chan struct{})}
	close(exec.proceed) // jobs complete immediately with exit 0
	runner, st := testRunner(t, exec, 2)
	ctx := context.Background()

	cases := []struct {
		action string
		start  domain.InstanceStatus
		want   domain.InstanceStatus
	}{
		{"start", domain.InstanceOffline, domain.InstanceOnline},
		{"stop", domain.InstanceOnline, domain.InstanceOffline},
		{"restart", domain.InstanceOffline, domain.InstanceOnline},
	}
	for _, tc := range cases {
		inst, err := st.CreateInstance(ctx, domain.Instance{ID: "i-" + tc.action, HostID: "h1", InstallPath: "/home/x", ScriptName: "xserver", Status: tc.start})
		if err != nil {
			t.Fatalf("create instance: %v", err)
		}
		if _, err := runner.EnqueueInstanceAction(ctx, testActor, inst, tc.action, true); err != nil {
			t.Fatalf("enqueue %s: %v", tc.action, err)
		}
		deadline := time.Now().Add(3 * time.Second)
		reconciled := false
		for time.Now().Before(deadline) {
			got, _ := st.GetInstance(ctx, inst.ID)
			if got.Status == tc.want {
				reconciled = true
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !reconciled {
			t.Fatalf("action %s: instance status not reconciled to %q", tc.action, tc.want)
		}
	}
}

func TestDifferentHostsRunConcurrently(t *testing.T) {
	exec := &gateExecutor{enter: make(chan struct{}, 16), proceed: make(chan struct{})}
	runner, _ := testRunner(t, exec, 1) // limit is per-host
	ctx := context.Background()

	if _, err := runner.EnqueueRawCommand(ctx, testActor, "host-a", "", "test", "cmd", false, false); err != nil {
		t.Fatalf("enqueue a: %v", err)
	}
	if _, err := runner.EnqueueRawCommand(ctx, testActor, "host-b", "", "test", "cmd", false, false); err != nil {
		t.Fatalf("enqueue b: %v", err)
	}
	// Both should start despite a per-host limit of 1, since they target
	// different hosts.
	for i := 0; i < 2; i++ {
		select {
		case <-exec.enter:
		case <-time.After(2 * time.Second):
			t.Fatal("expected commands on distinct hosts to run concurrently")
		}
	}
	close(exec.proceed)
}
