package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/app"
	"github.com/lgsm-gui/control-plane/backend/internal/config"
	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

const seedInstanceID = "inst-cs2-alpha"

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
	csrf string
}

func newTestAPI(t *testing.T) *apiClient {
	t.Helper()
	cfg := config.Config{
		Storage:           "memory",
		Executor:          "dry-run",
		SessionCookieName: "lgsm_gui_session",
		SessionTTL:        time.Hour,
		AppMasterKey:      "unit-test-master-key-0123456789",
		AllowedOrigin:     "*",
		HostConcurrency:   2,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := app.New(context.Background(), cfg, logger)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	srv := httptest.NewServer(NewServer(application).Routes())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &apiClient{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
}

func (c *apiClient) do(method, path string, body any) (*http.Response, []byte) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		payload, _ := json.Marshal(body)
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if isMutating(method) && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func (c *apiClient) setup() {
	c.t.Helper()
	resp, data := c.do(http.MethodPost, "/api/setup", map[string]string{
		"name": "Admin", "email": "admin@example.com", "password": "supersecret123",
	})
	if resp.StatusCode != http.StatusCreated {
		c.t.Fatalf("setup status = %d: %s", resp.StatusCode, data)
	}
	var out struct {
		User      domain.User `json:"user"`
		CSRFToken string      `json:"csrfToken"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		c.t.Fatalf("decode setup: %v", err)
	}
	if out.User.Role != domain.RoleAdmin {
		c.t.Fatalf("first user role = %q, want admin", out.User.Role)
	}
	c.csrf = out.CSRFToken
}

func TestSetupSessionAndReplay(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	resp, data := c.do(http.MethodGet, "/api/auth/session", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session status = %d", resp.StatusCode)
	}
	var sess struct {
		Authenticated bool        `json:"authenticated"`
		User          domain.User `json:"user"`
	}
	_ = json.Unmarshal(data, &sess)
	if !sess.Authenticated || sess.User.Email != "admin@example.com" {
		t.Fatalf("unexpected session: %s", data)
	}

	// Setup cannot run twice.
	resp, _ = c.do(http.MethodPost, "/api/setup", map[string]string{"email": "x@y.z", "password": "supersecret123"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("second setup status = %d, want 409", resp.StatusCode)
	}
}

func TestUnauthenticatedRejected(t *testing.T) {
	c := newTestAPI(t)
	resp, _ := c.do(http.MethodGet, "/api/dashboard", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("dashboard without session = %d, want 401", resp.StatusCode)
	}
}

func TestCSRFRequiredForMutations(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	saved := c.csrf
	c.csrf = "" // drop the CSRF header
	resp, _ := c.do(http.MethodPost, "/api/hosts", map[string]any{"name": "h", "address": "1.2.3.4"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mutation without CSRF = %d, want 403", resp.StatusCode)
	}

	c.csrf = saved
	resp, _ = c.do(http.MethodPost, "/api/hosts", map[string]any{"name": "h", "address": "1.2.3.4"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("mutation with CSRF = %d, want 201", resp.StatusCode)
	}
}

func TestHostCRUD(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	resp, data := c.do(http.MethodPost, "/api/hosts", map[string]any{"name": "new-host", "address": "10.0.0.9"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create host = %d: %s", resp.StatusCode, data)
	}
	var host domain.Host
	_ = json.Unmarshal(data, &host)
	if host.ID == "" || host.SSHPort != 22 {
		t.Fatalf("unexpected host: %s", data)
	}

	resp, data = c.do(http.MethodPatch, "/api/hosts/"+host.ID, map[string]any{"name": "renamed"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch host = %d: %s", resp.StatusCode, data)
	}
	_ = json.Unmarshal(data, &host)
	if host.Name != "renamed" {
		t.Fatalf("host not renamed: %s", data)
	}

	resp, _ = c.do(http.MethodDelete, "/api/hosts/"+host.ID, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete host = %d", resp.StatusCode)
	}
	resp, _ = c.do(http.MethodPatch, "/api/hosts/"+host.ID, map[string]any{"name": "x"})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("patch deleted host = %d, want 404", resp.StatusCode)
	}
}

func TestNotificationChannelSecretRedacted(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	resp, data := c.do(http.MethodPost, "/api/notification-channels", map[string]any{
		"name": "Ops", "type": "webhook", "enabled": true, "severity": "warning",
		"secret": "https://hooks.example.com/abc123",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create channel = %d: %s", resp.StatusCode, data)
	}
	var created domain.NotificationChannel
	_ = json.Unmarshal(data, &created)
	if created.Secret != "" {
		t.Fatalf("response leaked secret: %s", data)
	}
	if !created.SecretSet {
		t.Fatal("expected secretSet=true")
	}

	_, listData := c.do(http.MethodGet, "/api/notification-channels", nil)
	if bytes.Contains(listData, []byte("hooks.example.com")) {
		t.Fatalf("list leaked secret: %s", listData)
	}

	// Dashboard snapshot must also redact channel secrets.
	_, dashData := c.do(http.MethodGet, "/api/dashboard", nil)
	if bytes.Contains(dashData, []byte("hooks.example.com")) {
		t.Fatalf("dashboard leaked secret")
	}
}

func TestInstanceActionEnqueuesJob(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	resp, data := c.do(http.MethodPost, "/api/instances/"+seedInstanceID+"/actions/start", map[string]any{"confirmed": true})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start action = %d: %s", resp.StatusCode, data)
	}
	var job domain.Job
	_ = json.Unmarshal(data, &job)
	if job.ID == "" || job.Type != "start" {
		t.Fatalf("unexpected job: %s", data)
	}

	resp, data = c.do(http.MethodGet, "/api/jobs", nil)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(job.ID)) {
		t.Fatalf("jobs list missing new job: %s", data)
	}
}

func TestDangerousActionRequiresConfirmation(t *testing.T) {
	c := newTestAPI(t)
	c.setup()
	// stop is a dangerous action; without confirmed it must be blocked.
	resp, _ := c.do(http.MethodPost, "/api/instances/"+seedInstanceID+"/actions/stop", map[string]any{"confirmed": false})
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("unconfirmed dangerous action = %d, want 428", resp.StatusCode)
	}
}

func TestRoleEnforcement(t *testing.T) {
	c := newTestAPI(t)
	c.setup()

	// Admin creates an operator.
	resp, data := c.do(http.MethodPost, "/api/users", map[string]any{
		"name": "Op", "email": "op@example.com", "role": "operator", "password": "operatorpass123",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create operator = %d: %s", resp.StatusCode, data)
	}

	// Operator logs in via a fresh client/jar.
	opClient := newTestAPILoginAs(t, c.base, "op@example.com", "operatorpass123")

	// Operators may read instances...
	resp, _ = opClient.do(http.MethodGet, "/api/instances", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("operator list instances = %d, want 200", resp.StatusCode)
	}
	// ...but not the admin-only audit log or user management.
	resp, _ = opClient.do(http.MethodGet, "/api/audit", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("operator audit = %d, want 403", resp.StatusCode)
	}
	resp, _ = opClient.do(http.MethodPost, "/api/users", map[string]any{"email": "z@z.z", "password": "anotherpass123", "role": "viewer"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("operator create user = %d, want 403", resp.StatusCode)
	}
}

func newTestAPILoginAs(t *testing.T, base, email, password string) *apiClient {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &apiClient{t: t, base: base, http: &http.Client{Jar: jar}}
	resp, data := c.do(http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": password})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s = %d: %s", email, resp.StatusCode, data)
	}
	var out struct {
		CSRFToken string `json:"csrfToken"`
	}
	_ = json.Unmarshal(data, &out)
	c.csrf = out.CSRFToken
	return c
}

func TestLoginInvalidCredentials(t *testing.T) {
	c := newTestAPI(t)
	c.setup()
	resp, _ := c.do(http.MethodPost, "/api/auth/login", map[string]string{"email": "admin@example.com", "password": "wrongpassword"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login = %d, want 401", resp.StatusCode)
	}
}
