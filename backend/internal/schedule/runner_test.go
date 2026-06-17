package schedule

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type fakeStore struct {
	schedules map[string]domain.Schedule
	instances map[string]domain.Instance
	hosts     map[string]domain.Host
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		schedules: map[string]domain.Schedule{},
		instances: map[string]domain.Instance{},
		hosts:     map[string]domain.Host{},
	}
}

func (f *fakeStore) ListSchedules(context.Context) ([]domain.Schedule, error) {
	out := make([]domain.Schedule, 0, len(f.schedules))
	for _, s := range f.schedules {
		out = append(out, s)
	}
	return out, nil
}
func (f *fakeStore) UpdateSchedule(_ context.Context, s domain.Schedule) (domain.Schedule, error) {
	f.schedules[s.ID] = s
	return s, nil
}
func (f *fakeStore) GetInstance(_ context.Context, id string) (domain.Instance, error) {
	return f.instances[id], nil
}
func (f *fakeStore) GetHost(_ context.Context, id string) (domain.Host, error) {
	return f.hosts[id], nil
}

type fakeEnqueuer struct {
	instanceCalls int
	hostCalls     int
	lastAction    string
}

func (f *fakeEnqueuer) EnqueueInstanceAction(_ context.Context, _ domain.User, _ domain.Instance, action string, _ bool) (domain.Job, error) {
	f.instanceCalls++
	f.lastAction = action
	return domain.Job{}, nil
}
func (f *fakeEnqueuer) EnqueueHostAction(_ context.Context, _ domain.User, _ domain.Host, action string) (domain.Job, error) {
	f.hostCalls++
	f.lastAction = action
	return domain.Job{}, nil
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSchedulerArmsThenFires(t *testing.T) {
	st := newFakeStore()
	st.schedules["s1"] = domain.Schedule{ID: "s1", Action: "monitor", InstanceID: "i1", Cron: "*/5 * * * *", Timezone: "UTC", Enabled: true}
	st.instances["i1"] = domain.Instance{ID: "i1"}
	enq := &fakeEnqueuer{}
	s := NewScheduler(st, enq, discardLogger())

	s.now = func() time.Time { return time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC) }
	s.Tick(context.Background())
	if enq.instanceCalls != 0 {
		t.Fatalf("did not expect a fire on first sighting, got %d", enq.instanceCalls)
	}
	armed := st.schedules["s1"]
	if armed.NextRunAt == nil {
		t.Fatal("expected NextRunAt to be armed")
	}
	want := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	if !armed.NextRunAt.Equal(want) {
		t.Fatalf("NextRunAt = %v, want %v", armed.NextRunAt, want)
	}

	s.now = func() time.Time { return time.Date(2026, 1, 1, 0, 6, 0, 0, time.UTC) }
	s.Tick(context.Background())
	if enq.instanceCalls != 1 {
		t.Fatalf("expected 1 fire, got %d", enq.instanceCalls)
	}
	fired := st.schedules["s1"]
	if fired.LastRunAt == nil {
		t.Fatal("expected LastRunAt to be set after firing")
	}
	if !fired.NextRunAt.Equal(time.Date(2026, 1, 1, 0, 10, 0, 0, time.UTC)) {
		t.Fatalf("NextRunAt after fire = %v", fired.NextRunAt)
	}
}

func TestSchedulerSkipsDisabled(t *testing.T) {
	st := newFakeStore()
	st.schedules["s1"] = domain.Schedule{ID: "s1", Action: "monitor", InstanceID: "i1", Cron: "* * * * *", Timezone: "UTC", Enabled: false}
	enq := &fakeEnqueuer{}
	s := NewScheduler(st, enq, discardLogger())
	s.now = func() time.Time { return time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC) }
	s.Tick(context.Background())
	if enq.instanceCalls != 0 {
		t.Fatalf("disabled schedule should not fire, got %d", enq.instanceCalls)
	}
}

func TestSchedulerRespectsMaintenanceWindow(t *testing.T) {
	makeStore := func() *fakeStore {
		st := newFakeStore()
		st.instances["i1"] = domain.Instance{ID: "i1", Maintenance: domain.MaintenancePolicy{Mode: "window", Window: "Sun 03:00-05:00"}}
		return st
	}
	past := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Monday 04:00 is outside the Sunday window: must not fire.
	stOut := makeStore()
	stOut.schedules["s1"] = domain.Schedule{ID: "s1", Action: "update", InstanceID: "i1", Cron: "* * * * *", Timezone: "UTC", Enabled: true, NextRunAt: &past}
	enqOut := &fakeEnqueuer{}
	sOut := NewScheduler(stOut, enqOut, discardLogger())
	sOut.now = func() time.Time { return time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC) }
	sOut.Tick(context.Background())
	if enqOut.instanceCalls != 0 {
		t.Fatalf("maintenance action outside window should not fire, got %d", enqOut.instanceCalls)
	}
	if stOut.schedules["s1"].NextRunAt.Equal(past) {
		t.Fatal("NextRunAt should still advance when deferred")
	}

	// Sunday 04:00 is inside the window: must fire.
	stIn := makeStore()
	stIn.schedules["s1"] = domain.Schedule{ID: "s1", Action: "update", InstanceID: "i1", Cron: "* * * * *", Timezone: "UTC", Enabled: true, NextRunAt: &past}
	enqIn := &fakeEnqueuer{}
	sIn := NewScheduler(stIn, enqIn, discardLogger())
	sIn.now = func() time.Time { return time.Date(2026, 1, 4, 4, 0, 0, 0, time.UTC) }
	sIn.Tick(context.Background())
	if enqIn.instanceCalls != 1 {
		t.Fatalf("maintenance action inside window should fire, got %d", enqIn.instanceCalls)
	}
}
