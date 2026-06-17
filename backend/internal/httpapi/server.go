package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/lgsm-gui/control-plane/backend/internal/app"
	"github.com/lgsm-gui/control-plane/backend/internal/auth"
	"github.com/lgsm-gui/control-plane/backend/internal/domain"
	"github.com/lgsm-gui/control-plane/backend/internal/ids"
	"github.com/lgsm-gui/control-plane/backend/internal/jobs"
	"github.com/lgsm-gui/control-plane/backend/internal/lgsm"
)

type Server struct {
	app               *app.App
	jobStreamInterval time.Duration
	consoleInterval   time.Duration
	streamMaxDuration time.Duration
	authLimiter       *rateLimiter
}

func NewServer(app *app.App) *Server {
	return &Server{
		app:               app,
		jobStreamInterval: defaultJobStreamInterval,
		consoleInterval:   defaultConsoleInterval,
		streamMaxDuration: defaultStreamMaxDuration,
		authLimiter:       newRateLimiter(app.Config.AuthRateLimit, time.Minute),
	}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(secureHeaders)
	r.Use(maxBody(s.app.Config.MaxBodyBytes))
	r.Use(s.cors)
	r.Use(s.session)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "storage": s.app.Config.Storage})
	})

	r.Route("/api", func(r chi.Router) {
		r.Post("/setup", s.authLimiter.limitHandler(s.handleSetup))
		r.Post("/auth/login", s.authLimiter.limitHandler(s.handleLogin))
		r.Post("/auth/logout", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleLogout))
		r.Get("/auth/session", s.handleSession)
		r.Get("/dashboard", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleDashboard))

		r.Route("/users", func(r chi.Router) {
			r.Use(s.requireRoleMiddleware(domain.RoleAdmin))
			r.Get("/", s.handleListUsers)
			r.Post("/", s.handleCreateUser)
			r.Patch("/{id}", s.handleUpdateUser)
			r.Delete("/{id}", s.handleDeleteUser)
		})

		r.Route("/hosts", func(r chi.Router) {
			r.Use(s.requireRoleMiddleware(domain.RoleAdmin, domain.RoleOperator))
			r.Get("/", s.handleListHosts)
			r.Post("/", s.handleCreateHost)
			r.Patch("/{id}", s.handleUpdateHost)
			r.Delete("/{id}", s.handleDeleteHost)
			r.Post("/{id}/test-ssh", s.handleHostJob("test-ssh"))
			r.Post("/{id}/scan-lgsm", s.handleHostJob("scan-lgsm"))
		})

		r.Get("/games", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleListGames))

		r.Route("/instances", func(r chi.Router) {
			r.Use(s.requireRoleMiddleware(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer))
			r.Get("/", s.handleListInstances)
			r.Post("/", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleCreateInstance))
			r.Get("/{id}", s.handleGetInstance)
			r.Patch("/{id}/config", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handlePatchConfig))
			r.Post("/{id}/actions/{action}", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleInstanceAction))
			r.Get("/{id}/console/stream", s.handleConsoleStream)
			r.Post("/{id}/console/input", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleConsoleInput))
			r.Get("/{id}/files", s.handleListFiles)
			r.Get("/{id}/files/*", s.handleReadFile)
			r.Put("/{id}/files/*", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleFileMutation("write")))
			r.Post("/{id}/files/upload", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleFileMutation("upload")))
			r.Post("/{id}/files/extract", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleFileMutation("extract")))
			r.Post("/{id}/files/archive", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleFileMutation("archive")))
			r.Delete("/{id}/files/*", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleFileMutation("delete")))
		})

		r.Route("/schedules", func(r chi.Router) {
			r.Use(s.requireRoleMiddleware(domain.RoleAdmin, domain.RoleOperator))
			r.Get("/", s.handleListSchedules)
			r.Post("/", s.handleCreateSchedule)
			r.Patch("/{id}", s.handleUpdateSchedule)
			r.Delete("/{id}", s.handleDeleteSchedule)
		})

		r.Get("/updates", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleListUpdates))
		r.Post("/updates/{id}/approve", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleApproveUpdate))
		r.Post("/updates/{id}/defer", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleDeferUpdate))

		r.Route("/notification-channels", func(r chi.Router) {
			r.Use(s.requireRoleMiddleware(domain.RoleAdmin))
			r.Get("/", s.handleListNotificationChannels)
			r.Post("/", s.handleCreateNotificationChannel)
			r.Patch("/{id}", s.handleUpdateNotificationChannel)
			r.Delete("/{id}", s.handleDeleteNotificationChannel)
			r.Post("/{id}/test", s.handleTestNotificationChannel)
		})

		r.Get("/notifications", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleListNotifications))
		r.Get("/jobs", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleListJobs))
		r.Get("/jobs/{id}", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleGetJob))
		r.Get("/jobs/{id}/stream", s.requireRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer)(s.handleJobStream))
		r.Post("/jobs/{id}/cancel", s.requireRole(domain.RoleAdmin, domain.RoleOperator)(s.handleCancelJob))
		r.Get("/audit", s.requireRole(domain.RoleAdmin)(s.handleListAudit))
	})

	return r
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	complete, err := s.app.Store.SetupComplete(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	if complete {
		errorJSON(w, http.StatusConflict, "setup has already been completed")
		return
	}
	var input struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Email) == "" || len(input.Password) < 12 {
		errorJSON(w, http.StatusBadRequest, "email and a 12 character password are required")
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now().UTC()
	user, err := s.app.Store.CreateUser(r.Context(), domain.User{
		ID: ids.New("usr"), Name: input.Name, Email: strings.ToLower(input.Email), Role: domain.RoleAdmin,
		PasswordHash: hash, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		errorJSON(w, http.StatusConflict, err.Error())
		return
	}
	session, err := s.createSession(r, user)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, s.app.Config.SessionCookieName, session)
	s.audit(r, user.ID, "auth.setup", "user", user.ID, nil)
	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "csrfToken": session.CSRFToken})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, err := s.app.Store.GetUserByEmail(r.Context(), strings.ToLower(input.Email))
	if err != nil {
		errorJSON(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	ok, err := auth.VerifyPassword(input.Password, user.PasswordHash)
	if err != nil || !ok {
		errorJSON(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	session, err := s.createSession(r, user)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, s.app.Config.SessionCookieName, session)
	s.audit(r, user.ID, "auth.login", "user", user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "csrfToken": session.CSRFToken})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	session := sessionFromContext(r)
	if session.Token != "" {
		_ = s.app.Store.DeleteSession(r.Context(), session.Token)
	}
	http.SetCookie(w, &http.Cookie{Name: s.app.Config.SessionCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r)
	session := sessionFromContext(r)
	if user.ID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": user, "csrfToken": session.CSRFToken})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.app.Store.Snapshot(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range snapshot.NotificationChannels {
		snapshot.NotificationChannels[i] = snapshot.NotificationChannels[i].Redacted()
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListUsers(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string      `json:"name"`
		Email    string      `json:"email"`
		Role     domain.Role `json:"role"`
		Password string      `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now().UTC()
	user, err := s.app.Store.CreateUser(r.Context(), domain.User{ID: ids.New("usr"), Name: input.Name, Email: strings.ToLower(input.Email), Role: input.Role, PasswordHash: hash, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "user.create", "user", user.ID, map[string]any{"role": user.Role})
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	user, err := s.app.Store.GetUser(r.Context(), id)
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		Name string      `json:"name"`
		Role domain.Role `json:"role"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Name != "" {
		user.Name = input.Name
	}
	if input.Role != "" {
		user.Role = input.Role
	}
	user.UpdatedAt = time.Now().UTC()
	user, err = s.app.Store.UpdateUser(r.Context(), user)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "user.update", "user", user.ID, map[string]any{"role": user.Role})
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.app.Store.DeleteUser(r.Context(), id); err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "user.delete", "user", id, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListHosts(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListHosts(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleCreateHost(w http.ResponseWriter, r *http.Request) {
	var input domain.Host
	if !decodeJSON(w, r, &input) {
		return
	}
	now := time.Now().UTC()
	if input.ID == "" {
		input.ID = ids.New("host")
	}
	if input.SSHPort == 0 {
		input.SSHPort = 22
	}
	if input.Health == "" {
		input.Health = domain.HealthUnknown
	}
	if input.Labels == nil {
		input.Labels = map[string]string{}
	}
	input.CreatedAt = now
	input.UpdatedAt = now
	host, err := s.app.Store.CreateHost(r.Context(), input)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "host.create", "host", host.ID, map[string]any{"address": host.Address})
	writeJSON(w, http.StatusCreated, host)
}

func (s *Server) handleUpdateHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	host, err := s.app.Store.GetHost(r.Context(), id)
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input domain.Host
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Name != "" {
		host.Name = input.Name
	}
	if input.Address != "" {
		host.Address = input.Address
	}
	if input.SSHPort != 0 {
		host.SSHPort = input.SSHPort
	}
	if input.Username != "" {
		host.Username = input.Username
	}
	if input.AccessMode != "" {
		host.AccessMode = input.AccessMode
	}
	if input.Labels != nil {
		host.Labels = input.Labels
	}
	host.UpdatedAt = time.Now().UTC()
	host, err = s.app.Store.UpdateHost(r.Context(), host)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "host.update", "host", host.ID, nil)
	writeJSON(w, http.StatusOK, host)
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.app.Store.DeleteHost(r.Context(), id); err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "host.delete", "host", id, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleHostJob(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, err := s.app.Store.GetHost(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			statusFromError(w, err)
			return
		}
		job, err := s.app.Jobs.EnqueueHostAction(r.Context(), userFromContext(r), host, action)
		if err != nil {
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, job)
	}
}

func (s *Server) handleListGames(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListGames(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleListInstances(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListInstances(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleCreateInstance(w http.ResponseWriter, r *http.Request) {
	var input domain.Instance
	if !decodeJSON(w, r, &input) {
		return
	}
	if _, err := s.app.Store.GetHost(r.Context(), input.HostID); err != nil {
		statusFromError(w, err)
		return
	}
	now := time.Now().UTC()
	if input.ID == "" {
		input.ID = ids.New("inst")
	}
	if input.Status == "" {
		input.Status = domain.InstanceUnknown
	}
	if input.ConfigSnapshot == nil {
		input.ConfigSnapshot = map[string]string{}
	}
	if len(input.AllowedRoots) == 0 && input.InstallPath != "" {
		input.AllowedRoots = defaultRoots(input)
	}
	input.CreatedAt = now
	input.UpdatedAt = now
	instance, err := s.app.Store.CreateInstance(r.Context(), input)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "instance.create", "instance", instance.ID, map[string]any{"scriptName": instance.ScriptName})
	writeJSON(w, http.StatusCreated, instance)
}

func (s *Server) handleGetInstance(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, instance)
}

func (s *Server) handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		Values map[string]string `json:"values"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if instance.ConfigSnapshot == nil {
		instance.ConfigSnapshot = map[string]string{}
	}
	for key, value := range input.Values {
		if lgsm.IsSecretKey(key) && userFromContext(r).Role != domain.RoleAdmin {
			errorJSON(w, http.StatusForbidden, "only admins can edit secret config values")
			return
		}
		instance.ConfigSnapshot[key] = value
	}
	instance.UpdatedAt = time.Now().UTC()
	instance, err = s.app.Store.UpdateInstance(r.Context(), instance)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "instance.config.update", "instance", instance.ID, map[string]any{"keys": keys(input.Values)})
	writeJSON(w, http.StatusOK, instance)
}

func (s *Server) handleInstanceAction(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		Confirmed bool `json:"confirmed"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	job, err := s.app.Jobs.EnqueueInstanceAction(r.Context(), userFromContext(r), instance, chi.URLParam(r, "action"), input.Confirmed)
	if err != nil {
		if errors.Is(err, lgsm.ErrConfirmationNeeded) {
			errorJSON(w, http.StatusPreconditionRequired, err.Error())
			return
		}
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleConsoleStream(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	host, err := s.app.Store.GetHost(r.Context(), instance.HostID)
	if err != nil {
		statusFromError(w, err)
		return
	}
	setSSEHeaders(w)
	rc := http.NewResponseController(w)
	flush := func() { _ = rc.Flush() }
	command := "tmux capture-pane -pt " + lgsm.ShellQuote(instance.ScriptName) + " -S -200 2>/dev/null || tail -n 200 " + lgsm.ShellQuote(instance.InstallPath+"/log/console/"+instance.ScriptName+"-console.log") + " 2>/dev/null || true"
	s.streamConsole(r.Context(), w, flush, host, command)
}

// streamConsole tails the instance console by re-capturing on an interval and
// emitting only the lines that are new since the previous capture.
func (s *Server) streamConsole(ctx context.Context, w io.Writer, flush func(), host domain.Host, command string) {
	var prev []string
	timeout := time.NewTimer(s.streamMaxDuration)
	defer timeout.Stop()
	ticker := time.NewTicker(s.consoleInterval)
	defer ticker.Stop()

	for {
		result, err := s.app.Executor.Run(ctx, lgsm.CommandRequest{Host: host, User: host.Username, Command: command, Timeout: 20 * time.Second})
		switch {
		case err != nil && result.Stdout == "":
			writeSSEEvent(w, "line", domain.JobLog{At: time.Now().UTC(), Stream: "stderr", Line: err.Error()})
		default:
			lines := splitConsoleLines(result.Stdout)
			for _, line := range newConsoleLines(prev, lines) {
				writeSSEEvent(w, "line", domain.JobLog{At: time.Now().UTC(), Stream: "stdout", Line: line})
			}
			prev = lines
		}
		flush()

		select {
		case <-ctx.Done():
			return
		case <-timeout.C:
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) handleConsoleInput(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		Command string `json:"command"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	command := "tmux send-keys -t " + lgsm.ShellQuote(instance.ScriptName) + " " + lgsm.ShellQuote(input.Command) + " C-m"
	job, err := s.app.Jobs.EnqueueRawCommand(r.Context(), userFromContext(r), instance.HostID, instance.ID, "console.input", command, true, true)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r, userFromContext(r).ID, "instance.console.input", "instance", instance.ID, map[string]any{"command": input.Command})
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	requested := r.URL.Query().Get("path")
	if requested == "" {
		now := time.Now().UTC()
		entries := []domain.FileEntry{}
		for _, root := range instance.AllowedRoots {
			entries = append(entries, domain.FileEntry{Name: root.Name, Path: root.Path, Type: "directory", Mode: "0750", Owner: instance.LinuxUser, Group: instance.LinuxUser, Modified: now, ReadOnly: root.ReadOnly})
		}
		writeJSON(w, http.StatusOK, entries)
		return
	}
	root, resolved, err := s.resolveInstancePath(r, instance, requested)
	if err != nil {
		errorJSON(w, http.StatusForbidden, err.Error())
		return
	}
	host, err := s.app.Store.GetHost(r.Context(), instance.HostID)
	if err != nil {
		statusFromError(w, err)
		return
	}
	command := "find " + lgsm.ShellQuote(resolved) + " -maxdepth 1 -mindepth 1 -printf '%f\\t%p\\t%y\\t%s\\t%m\\t%u\\t%g\\t%T@\\n' 2>/dev/null | sort"
	result, err := s.app.Executor.Run(r.Context(), lgsm.CommandRequest{Host: host, User: host.Username, Command: command, Timeout: 20 * time.Second})
	if err != nil && result.Stdout == "" {
		errorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, parseFileEntries(result.Stdout, root.ReadOnly))
}

func (s *Server) handleReadFile(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	requested := chi.URLParam(r, "*")
	instance, err := s.app.Store.GetInstance(r.Context(), id)
	if err != nil {
		statusFromError(w, err)
		return
	}
	if len(instance.AllowedRoots) == 0 {
		errorJSON(w, http.StatusForbidden, "instance has no allowed file roots")
		return
	}
	_, resolved, err := s.resolveInstancePath(r, instance, requested)
	if err != nil {
		errorJSON(w, http.StatusForbidden, err.Error())
		return
	}
	host, err := s.app.Store.GetHost(r.Context(), instance.HostID)
	if err != nil {
		statusFromError(w, err)
		return
	}
	command := "test -f " + lgsm.ShellQuote(resolved) + " && sed -n '1,4000p' " + lgsm.ShellQuote(resolved)
	result, err := s.app.Executor.Run(r.Context(), lgsm.CommandRequest{Host: host, User: host.Username, Command: command, Timeout: 20 * time.Second})
	if err != nil && result.Stdout == "" {
		errorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": resolved, "content": result.Stdout, "stderr": result.Stderr})
}

func (s *Server) handleFileMutation(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instance, err := s.app.Store.GetInstance(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			statusFromError(w, err)
			return
		}
		var input struct {
			Path        string `json:"path"`
			Content     string `json:"content"`
			Source      string `json:"source"`
			Destination string `json:"destination"`
			Confirmed   bool   `json:"confirmed"`
		}
		_ = json.NewDecoder(r.Body).Decode(&input)
		requested := chi.URLParam(r, "*")
		if requested == "" {
			requested = input.Path
		}
		_, resolved, err := s.resolveInstancePath(r, instance, requested)
		if err != nil {
			errorJSON(w, http.StatusForbidden, err.Error())
			return
		}
		command, dangerous, err := fileMutationCommand(action, resolved, input)
		if err != nil {
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		job, err := s.app.Jobs.EnqueueRawCommand(r.Context(), userFromContext(r), instance.HostID, instance.ID, "file."+action, command, dangerous, input.Confirmed || action == "write" || action == "upload" || action == "archive")
		if err != nil {
			if errors.Is(err, lgsm.ErrConfirmationNeeded) {
				errorJSON(w, http.StatusPreconditionRequired, err.Error())
				return
			}
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		s.audit(r, userFromContext(r).ID, "instance.file."+action, "instance", instance.ID, map[string]any{"path": resolved})
		writeJSON(w, http.StatusAccepted, job)
	}
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListSchedules(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var input domain.Schedule
	if !decodeJSON(w, r, &input) {
		return
	}
	now := time.Now().UTC()
	if input.ID == "" {
		input.ID = ids.New("sched")
	}
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	input.Enabled = true
	input.CreatedAt = now
	input.UpdatedAt = now
	schedule, err := s.app.Store.CreateSchedule(r.Context(), input)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "schedule.create", "schedule", schedule.ID, map[string]any{"action": schedule.Action, "cron": schedule.Cron})
	writeJSON(w, http.StatusCreated, schedule)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	schedule, err := s.app.Store.GetSchedule(r.Context(), id)
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input domain.Schedule
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Name != "" {
		schedule.Name = input.Name
	}
	if input.Action != "" {
		schedule.Action = input.Action
	}
	if input.InstanceID != "" {
		schedule.InstanceID = input.InstanceID
	}
	if input.HostID != "" {
		schedule.HostID = input.HostID
	}
	if input.Cron != "" {
		schedule.Cron = input.Cron
	}
	if input.Timezone != "" {
		schedule.Timezone = input.Timezone
	}
	schedule.Enabled = input.Enabled
	schedule.UpdatedAt = time.Now().UTC()
	schedule, err = s.app.Store.UpdateSchedule(r.Context(), schedule)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "schedule.update", "schedule", schedule.ID, map[string]any{"enabled": schedule.Enabled})
	writeJSON(w, http.StatusOK, schedule)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.app.Store.DeleteSchedule(r.Context(), id); err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "schedule.delete", "schedule", id, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListUpdates(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListUpdates(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleApproveUpdate(w http.ResponseWriter, r *http.Request) {
	update, err := s.app.Store.GetUpdate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		RunNow bool `json:"runNow"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	now := time.Now().UTC()
	update.Status = "approved"
	update.ApprovedAt = &now
	update, err = s.app.Store.UpdateUpdate(r.Context(), update)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "update.approve", "update", update.ID, map[string]any{"runNow": input.RunNow})
	if input.RunNow {
		instance, err := s.app.Store.GetInstance(r.Context(), update.InstanceID)
		if err != nil {
			statusFromError(w, err)
			return
		}
		job, err := s.app.Jobs.EnqueueInstanceAction(r.Context(), userFromContext(r), instance, "update", true)
		if err != nil {
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"update": update, "job": job})
		return
	}
	writeJSON(w, http.StatusOK, update)
}

func (s *Server) handleDeferUpdate(w http.ResponseWriter, r *http.Request) {
	update, err := s.app.Store.GetUpdate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input struct {
		DeferredTo string `json:"deferredTo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	deferredTo, err := time.Parse(time.RFC3339, input.DeferredTo)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "deferredTo must be RFC3339")
		return
	}
	update.Status = "deferred"
	update.DeferredTo = &deferredTo
	update, err = s.app.Store.UpdateUpdate(r.Context(), update)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "update.defer", "update", update.ID, map[string]any{"deferredTo": input.DeferredTo})
	writeJSON(w, http.StatusOK, update)
}

func (s *Server) handleListNotificationChannels(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListNotificationChannels(r.Context())
	for i := range items {
		items[i] = items[i].Redacted()
	}
	respondList(w, items, err)
}

func (s *Server) handleCreateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	var input domain.NotificationChannel
	if !decodeJSON(w, r, &input) {
		return
	}
	now := time.Now().UTC()
	if input.ID == "" {
		input.ID = ids.New("chan")
	}
	if input.Severity == "" {
		input.Severity = domain.SeverityInfo
	}
	if input.Secret != "" {
		encrypted, err := s.app.Cipher.Encrypt(input.Secret)
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, err.Error())
			return
		}
		input.Secret = encrypted
	}
	input.SecretSet = false
	input.CreatedAt = now
	input.UpdatedAt = now
	channel, err := s.app.Store.CreateNotificationChannel(r.Context(), input)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "notification-channel.create", "notification-channel", channel.ID, map[string]any{"type": channel.Type})
	writeJSON(w, http.StatusCreated, channel.Redacted())
}

func (s *Server) handleUpdateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	channel, err := s.app.Store.GetNotificationChannel(r.Context(), id)
	if err != nil {
		statusFromError(w, err)
		return
	}
	var input domain.NotificationChannel
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Name != "" {
		channel.Name = input.Name
	}
	if input.Type != "" {
		channel.Type = input.Type
	}
	if input.Severity != "" {
		channel.Severity = input.Severity
	}
	if input.Filters != nil {
		channel.Filters = input.Filters
	}
	if input.Config != nil {
		channel.Config = input.Config
	}
	if input.Secret != "" {
		encrypted, err := s.app.Cipher.Encrypt(input.Secret)
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, err.Error())
			return
		}
		channel.Secret = encrypted
	}
	channel.Enabled = input.Enabled
	channel.UpdatedAt = time.Now().UTC()
	channel, err = s.app.Store.UpdateNotificationChannel(r.Context(), channel)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "notification-channel.update", "notification-channel", channel.ID, map[string]any{"enabled": channel.Enabled})
	writeJSON(w, http.StatusOK, channel.Redacted())
}

func (s *Server) handleDeleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.app.Store.DeleteNotificationChannel(r.Context(), id); err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "notification-channel.delete", "notification-channel", id, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestNotificationChannel(w http.ResponseWriter, r *http.Request) {
	channel, err := s.app.Store.GetNotificationChannel(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	now := time.Now().UTC()
	notification := domain.Notification{
		ID: ids.New("note"), Type: "channel_test", Severity: channel.Severity,
		Title: "Notification channel test", Body: "Test event for " + channel.Name,
		CreatedAt: now,
	}
	if err := s.app.Notify.Test(r.Context(), channel, notification); err != nil {
		s.audit(r, userFromContext(r).ID, "notification-channel.test", "notification-channel", channel.ID, map[string]any{"ok": false})
		errorJSON(w, http.StatusBadGateway, "delivery failed: "+err.Error())
		return
	}
	stored, err := s.app.Store.CreateNotification(r.Context(), notification)
	if err != nil {
		statusFromError(w, err)
		return
	}
	s.audit(r, userFromContext(r).ID, "notification-channel.test", "notification-channel", channel.ID, map[string]any{"ok": true})
	writeJSON(w, http.StatusAccepted, stored)
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListNotifications(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListJobs(r.Context())
	respondList(w, items, err)
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	item, err := s.app.Store.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.app.Jobs.Cancel(r.Context(), userFromContext(r), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, jobs.ErrJobNotRunning) {
			errorJSON(w, http.StatusConflict, err.Error())
			return
		}
		statusFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleJobStream(w http.ResponseWriter, r *http.Request) {
	job, err := s.app.Store.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		statusFromError(w, err)
		return
	}
	setSSEHeaders(w)
	rc := http.NewResponseController(w)
	flush := func() { _ = rc.Flush() }
	streamJobLogs(r.Context(), w, flush, func() (domain.Job, error) {
		return s.app.Store.GetJob(r.Context(), job.ID)
	}, s.jobStreamInterval, s.streamMaxDuration)
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Store.ListAuditEvents(r.Context())
	respondList(w, items, err)
}

func (s *Server) resolveInstancePath(r *http.Request, instance domain.Instance, requested string) (domain.AllowedRoot, string, error) {
	if len(instance.AllowedRoots) == 0 {
		return domain.AllowedRoot{}, "", lgsm.ErrPathOutsideSandbox
	}
	root := instance.AllowedRoots[0]
	rootName := r.URL.Query().Get("root")
	if rootName != "" {
		for _, candidate := range instance.AllowedRoots {
			if candidate.Name == rootName || path.Base(candidate.Path) == rootName {
				root = candidate
				break
			}
		}
	}
	resolved, err := lgsm.ResolveAllowedPath(root, requested, userFromContext(r).Role == domain.RoleAdmin)
	return root, resolved, err
}

func fileMutationCommand(action, resolved string, input struct {
	Path        string `json:"path"`
	Content     string `json:"content"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Confirmed   bool   `json:"confirmed"`
}) (string, bool, error) {
	snapshotDir := path.Dir(resolved) + "/.lgsm-gui-snapshots"
	snapshot := snapshotDir + "/" + path.Base(resolved) + "." + time.Now().UTC().Format("20060102T150405Z")
	switch action {
	case "write", "upload":
		command := "mkdir -p " + lgsm.ShellQuote(path.Dir(resolved)) + " " + lgsm.ShellQuote(snapshotDir) +
			"; test -f " + lgsm.ShellQuote(resolved) + " && cp -p " + lgsm.ShellQuote(resolved) + " " + lgsm.ShellQuote(snapshot) + " || true" +
			"; tmp=$(mktemp " + lgsm.ShellQuote(path.Dir(resolved)+"/.lgsm-gui.XXXXXX") + ")" +
			"; printf %s " + lgsm.ShellQuote(input.Content) + " > \"$tmp\"" +
			"; mv \"$tmp\" " + lgsm.ShellQuote(resolved)
		return command, false, nil
	case "delete":
		command := "mkdir -p " + lgsm.ShellQuote(snapshotDir) +
			"; test -f " + lgsm.ShellQuote(resolved) + " && cp -p " + lgsm.ShellQuote(resolved) + " " + lgsm.ShellQuote(snapshot) + " || true" +
			"; rm -rf -- " + lgsm.ShellQuote(resolved)
		return command, true, nil
	case "archive":
		destination := input.Destination
		if destination == "" {
			destination = resolved + ".tar.gz"
		}
		return "tar -czf " + lgsm.ShellQuote(destination) + " -C " + lgsm.ShellQuote(path.Dir(resolved)) + " " + lgsm.ShellQuote(path.Base(resolved)), false, nil
	case "extract":
		destination := input.Destination
		if destination == "" {
			destination = path.Dir(resolved)
		}
		return "mkdir -p " + lgsm.ShellQuote(destination) + "; tar -xzf " + lgsm.ShellQuote(resolved) + " -C " + lgsm.ShellQuote(destination), true, nil
	default:
		return "", false, errors.New("unsupported file action")
	}
}

func parseFileEntries(output string, readOnly bool) []domain.FileEntry {
	entries := []domain.FileEntry{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "\t")
		if len(parts) < 8 {
			continue
		}
		entryType := "file"
		if parts[2] == "d" {
			entryType = "directory"
		}
		size := parseInt64(parts[3])
		modified := time.Now().UTC()
		if unixSeconds := parseFloat(parts[7]); unixSeconds > 0 {
			seconds := int64(unixSeconds)
			nanos := int64((unixSeconds - float64(seconds)) * 1_000_000_000)
			modified = time.Unix(seconds, nanos).UTC()
		}
		entries = append(entries, domain.FileEntry{
			Name: parts[0], Path: parts[1], Type: entryType, Size: size, Mode: parts[4],
			Owner: parts[5], Group: parts[6], Modified: modified, ReadOnly: readOnly,
		})
	}
	return entries
}

func parseInt64(value string) int64 {
	var result int64
	for _, char := range value {
		if char < '0' || char > '9' {
			break
		}
		result = result*10 + int64(char-'0')
	}
	return result
}

func parseFloat(value string) float64 {
	var whole float64
	var frac float64
	var scale float64 = 1
	decimal := false
	for _, char := range value {
		if char == '.' {
			decimal = true
			continue
		}
		if char < '0' || char > '9' {
			break
		}
		if decimal {
			scale *= 10
			frac += float64(char-'0') / scale
		} else {
			whole = whole*10 + float64(char-'0')
		}
	}
	return whole + frac
}

func defaultRoots(instance domain.Instance) []domain.AllowedRoot {
	return []domain.AllowedRoot{
		{Name: "LinuxGSM config", Path: instance.InstallPath + "/lgsm/config-lgsm/" + instance.ScriptName, ReadOnly: false},
		{Name: "serverfiles", Path: instance.InstallPath + "/serverfiles", ReadOnly: false},
		{Name: "logs", Path: instance.InstallPath + "/log", ReadOnly: true},
		{Name: "backups", Path: instance.InstallPath + "/lgsm/backup", ReadOnly: false},
	}
}

func keys(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	return result
}
