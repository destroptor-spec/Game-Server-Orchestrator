package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

// TestPostgresStoreRoundTrip exercises the table-level repository methods
// against a real PostgreSQL instance. Set LGSMGUI_TEST_DATABASE_URL to run it
// (e.g. via the Podman helper in docs/TESTING.md); it is skipped otherwise.
func TestPostgresStoreRoundTrip(t *testing.T) {
	url := os.Getenv("LGSMGUI_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set LGSMGUI_TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx := context.Background()
	ps, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { ps.Close() })

	if _, err := ps.pool.Exec(ctx, "TRUNCATE users,sessions,hosts,instances,jobs,schedules,updates,notification_channels,notifications,audit_events CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	ps.SetRetention(50, 50)

	now := time.Now().UTC().Truncate(time.Millisecond)
	mustCreate(t, "user", func() error {
		_, err := ps.CreateUser(ctx, domain.User{ID: "u1", Name: "Admin", Email: "admin@test", Role: domain.RoleAdmin, PasswordHash: "hash", CreatedAt: now, UpdatedAt: now})
		return err
	})
	mustCreate(t, "host", func() error {
		_, err := ps.CreateHost(ctx, domain.Host{ID: "h1", Name: "edge", Address: "10.0.0.1", SSHPort: 22, Username: "prov", AccessMode: "sudo", Health: domain.HealthHealthy, Labels: map[string]string{"tier": "prod"}, CreatedAt: now, UpdatedAt: now})
		return err
	})
	mustCreate(t, "instance", func() error {
		_, err := ps.CreateInstance(ctx, domain.Instance{ID: "i1", HostID: "h1", Name: "CS2", GameID: "cs2", LinuxUser: "cs2", InstallPath: "/home/cs2", ScriptName: "cs2server", ConfigPath: "/x", Status: domain.InstanceOnline, ConfigSnapshot: map[string]string{"maxplayers": "24"}, CreatedAt: now, UpdatedAt: now})
		return err
	})
	mustCreate(t, "job", func() error {
		_, err := ps.CreateJob(ctx, domain.Job{ID: "j1", Type: "start", Status: domain.JobQueued, HostID: "h1", InstanceID: "i1", ActorID: "u1", Command: "./cs2server start", CreatedAt: now, UpdatedAt: now})
		return err
	})
	if err := ps.AppendJobLog(ctx, "j1", domain.JobLog{At: now, Stream: "stdout", Line: "hello"}); err != nil {
		t.Fatalf("append log: %v", err)
	}
	mustCreate(t, "channel", func() error {
		_, err := ps.CreateNotificationChannel(ctx, domain.NotificationChannel{ID: "c1", Name: "ops", Type: "webhook", Enabled: true, Severity: domain.SeverityWarning, Secret: "enc:v1:abc", Config: map[string]string{"k": "v"}, CreatedAt: now, UpdatedAt: now})
		return err
	})
	mustCreate(t, "session", func() error {
		_, err := ps.CreateSession(ctx, domain.Session{Token: "tok", UserID: "u1", CSRFToken: "csrf", ExpiresAt: now.Add(time.Hour), CreatedAt: now})
		return err
	})

	// Reopen against the same database to prove state is loaded from the tables
	// (not from the in-memory seed or a snapshot blob).
	reopened, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })

	if u, err := reopened.GetUserByEmail(ctx, "admin@test"); err != nil || u.PasswordHash != "hash" {
		t.Fatalf("user not persisted with hash: %v / %+v", err, u)
	}
	if h, err := reopened.GetHost(ctx, "h1"); err != nil || h.Labels["tier"] != "prod" {
		t.Fatalf("host labels not persisted: %v / %+v", err, h)
	}
	inst, err := reopened.GetInstance(ctx, "i1")
	if err != nil || inst.Status != domain.InstanceOnline || inst.ConfigSnapshot["maxplayers"] != "24" {
		t.Fatalf("instance not persisted: %v / %+v", err, inst)
	}
	if j, err := reopened.GetJob(ctx, "j1"); err != nil || len(j.Logs) != 1 || j.Logs[0].Line != "hello" {
		t.Fatalf("job logs not persisted: %v / %+v", err, j)
	}
	if c, err := reopened.GetNotificationChannel(ctx, "c1"); err != nil || c.Secret != "enc:v1:abc" || c.Config["k"] != "v" {
		t.Fatalf("channel secret/config not persisted at rest: %v / %+v", err, c)
	}
	if sess, err := reopened.GetSession(ctx, "tok"); err != nil || sess.UserID != "u1" {
		t.Fatalf("session not persisted across restart: %v / %+v", err, sess)
	}

	// Per-row update must persist without rewriting the whole state.
	inst.Status = domain.InstanceOffline
	if _, err := reopened.UpdateInstance(ctx, inst); err != nil {
		t.Fatalf("update instance: %v", err)
	}
	// Per-row delete.
	if err := reopened.DeleteNotificationChannel(ctx, "c1"); err != nil {
		t.Fatalf("delete channel: %v", err)
	}

	final, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatalf("final reopen: %v", err)
	}
	t.Cleanup(func() { final.Close() })
	if inst, _ := final.GetInstance(ctx, "i1"); inst.Status != domain.InstanceOffline {
		t.Fatalf("instance update not persisted, status=%q", inst.Status)
	}
	if _, err := final.GetNotificationChannel(ctx, "c1"); err == nil {
		t.Fatal("deleted channel should not load after restart")
	}
}

func mustCreate(t *testing.T, label string, fn func() error) {
	t.Helper()
	if err := fn(); err != nil {
		t.Fatalf("create %s: %v", label, err)
	}
}
