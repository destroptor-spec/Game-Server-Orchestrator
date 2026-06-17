package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

func TestUserLifecycle(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()

	if complete, _ := s.SetupComplete(ctx); complete {
		t.Fatal("fresh store should not be setup-complete")
	}
	user := domain.User{ID: "u1", Email: "a@b.c", Role: domain.RoleAdmin}
	if _, err := s.CreateUser(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if complete, _ := s.SetupComplete(ctx); !complete {
		t.Fatal("store should be setup-complete after first user")
	}
	if _, err := s.CreateUser(ctx, domain.User{ID: "u2", Email: "A@B.C"}); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("duplicate email should be ErrAlreadyExists, got %v", err)
	}
	got, err := s.GetUserByEmail(ctx, "a@b.c")
	if err != nil || got.ID != "u1" {
		t.Fatalf("get by email: %v / %+v", err, got)
	}
	if _, err := s.GetUser(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing user should be ErrNotFound, got %v", err)
	}
	if err := s.DeleteUser(ctx, "u1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetUser(ctx, "u1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("user should be gone after delete")
	}
}

func TestJobLogAppend(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	job, _ := s.CreateJob(ctx, domain.Job{ID: "j1", Status: domain.JobQueued})
	if err := s.AppendJobLog(ctx, job.ID, domain.JobLog{Line: "hello", At: time.Now()}); err != nil {
		t.Fatalf("append: %v", err)
	}
	got, _ := s.GetJob(ctx, "j1")
	if len(got.Logs) != 1 || got.Logs[0].Line != "hello" {
		t.Fatalf("log not appended: %+v", got.Logs)
	}
	if err := s.AppendJobLog(ctx, "missing", domain.JobLog{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("append to missing job = %v", err)
	}
}

func TestUpdateMissingReturnsNotFound(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	if _, err := s.UpdateHost(ctx, domain.Host{ID: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing host = %v", err)
	}
	if _, err := s.UpdateSchedule(ctx, domain.Schedule{ID: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing schedule = %v", err)
	}
	if _, err := s.UpdateNotificationChannel(ctx, domain.NotificationChannel{ID: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing channel = %v", err)
	}
}

func TestSnapshotIncludesSeedData(t *testing.T) {
	s := NewMemoryStore()
	snap, err := s.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Games) == 0 || len(snap.Hosts) == 0 || len(snap.Instances) == 0 {
		t.Fatalf("snapshot missing seed data: %+v", snap)
	}
}

func TestJobLogRetention(t *testing.T) {
	s := NewMemoryStore()
	s.SetRetention(3, 0)
	ctx := context.Background()
	if _, err := s.CreateJob(ctx, domain.Job{ID: "j"}); err != nil {
		t.Fatalf("create job: %v", err)
	}
	for i := 0; i < 6; i++ {
		_ = s.AppendJobLog(ctx, "j", domain.JobLog{Line: fmt.Sprintf("line-%d", i)})
	}
	got, _ := s.GetJob(ctx, "j")
	if len(got.Logs) != 3 {
		t.Fatalf("retained %d log lines, want 3", len(got.Logs))
	}
	if got.Logs[0].Line != "line-3" || got.Logs[2].Line != "line-5" {
		t.Fatalf("expected the most recent lines, got %+v", got.Logs)
	}
}

func TestAuditRetention(t *testing.T) {
	s := NewMemoryStore()
	s.SetRetention(0, 2)
	ctx := context.Background()
	base := time.Now().UTC()
	for i := 0; i < 5; i++ {
		_, _ = s.CreateAuditEvent(ctx, domain.AuditEvent{ID: fmt.Sprintf("a%d", i), CreatedAt: base.Add(time.Duration(i+1) * time.Minute)})
	}
	events, _ := s.ListAuditEvents(ctx)
	if len(events) != 2 {
		t.Fatalf("retained %d audit events, want 2", len(events))
	}
	// ListAuditEvents sorts newest first.
	if events[0].ID != "a4" || events[1].ID != "a3" {
		t.Fatalf("expected newest events retained, got %s,%s", events[0].ID, events[1].ID)
	}
}

func TestPurgeExpiredSessions(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	now := time.Now().UTC()
	_, _ = s.CreateSession(ctx, domain.Session{Token: "live", ExpiresAt: now.Add(time.Hour)})
	_, _ = s.CreateSession(ctx, domain.Session{Token: "stale1", ExpiresAt: now.Add(-time.Minute)})
	_, _ = s.CreateSession(ctx, domain.Session{Token: "stale2", ExpiresAt: now.Add(-time.Hour)})

	removed, err := s.PurgeExpiredSessions(ctx)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if removed != 2 {
		t.Fatalf("removed %d sessions, want 2", removed)
	}
	if _, err := s.GetSession(ctx, "live"); err != nil {
		t.Fatalf("live session should remain: %v", err)
	}
	if _, err := s.GetSession(ctx, "stale1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("expired session should be gone")
	}
}

func TestReplaceAllLoadsSessionsAndKeepsGames(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	snapshot := domain.DashboardSnapshot{
		Users: []domain.User{{ID: "u1", Email: "a@b.c", Role: domain.RoleAdmin, PasswordHash: "hash"}},
	}
	sessions := []domain.Session{{Token: "tok", UserID: "u1", ExpiresAt: time.Now().Add(time.Hour)}}
	s.replaceAll(snapshot, sessions)

	if got, _ := s.GetUser(ctx, "u1"); got.PasswordHash != "hash" {
		t.Fatalf("user not loaded with hash: %+v", got)
	}
	if got, err := s.GetSession(ctx, "tok"); err != nil || got.UserID != "u1" {
		t.Fatalf("session not loaded: %v / %+v", err, got)
	}
	if games, _ := s.ListGames(ctx); len(games) == 0 {
		t.Fatal("seeded game catalog should be preserved when snapshot carries none")
	}
}
