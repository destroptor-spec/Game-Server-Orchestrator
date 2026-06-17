package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/auth"
	"github.com/lgsm-gui/control-plane/backend/internal/domain"
	"github.com/lgsm-gui/control-plane/backend/internal/ids"
	"github.com/lgsm-gui/control-plane/backend/internal/store"
)

type contextKey string

const (
	userContextKey    contextKey = "user"
	sessionContextKey contextKey = "session"
)

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (origin == s.app.Config.AllowedOrigin || s.app.Config.AllowedOrigin == "*") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.app.Config.SessionCookieName)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		session, err := s.app.Store.GetSession(r.Context(), cookie.Value)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.app.Store.GetUser(r.Context(), session.UserID)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), sessionContextKey, session)
		ctx = context.WithValue(ctx, userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireRole(roles ...domain.Role) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.authorize(w, r, roles) {
				return
			}
			next(w, r)
		}
	}
}

func (s *Server) requireRoleMiddleware(roles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !s.authorize(w, r, roles) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, roles []domain.Role) bool {
	user := userFromContext(r)
	if user.ID == "" {
		errorJSON(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	if !roleIn(user.Role, roles) {
		errorJSON(w, http.StatusForbidden, "insufficient role")
		return false
	}
	if isMutating(r.Method) {
		session := sessionFromContext(r)
		if session.CSRFToken == "" || r.Header.Get("X-CSRF-Token") != session.CSRFToken {
			errorJSON(w, http.StatusForbidden, "csrf token required")
			return false
		}
	}
	return true
}

func userFromContext(r *http.Request) domain.User {
	user, _ := r.Context().Value(userContextKey).(domain.User)
	return user
}

func sessionFromContext(r *http.Request) domain.Session {
	session, _ := r.Context().Value(sessionContextKey).(domain.Session)
	return session
}

func roleIn(role domain.Role, roles []domain.Role) bool {
	for _, candidate := range roles {
		if role == candidate {
			return true
		}
	}
	return false
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func errorJSON(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func respondList[T any](w http.ResponseWriter, items []T, err error) {
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func statusFromError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		errorJSON(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrAlreadyExists):
		errorJSON(w, http.StatusConflict, err.Error())
	default:
		errorJSON(w, http.StatusInternalServerError, err.Error())
	}
}

func setSessionCookie(w http.ResponseWriter, name string, session domain.Session) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: session.Token, Path: "/", Expires: session.ExpiresAt,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) createSession(r *http.Request, user domain.User) (domain.Session, error) {
	token, err := newToken()
	if err != nil {
		return domain.Session{}, err
	}
	csrf, err := newToken()
	if err != nil {
		return domain.Session{}, err
	}
	now := time.Now().UTC()
	return s.app.Store.CreateSession(r.Context(), domain.Session{
		Token: token, UserID: user.ID, CSRFToken: csrf, CreatedAt: now, ExpiresAt: now.Add(s.app.Config.SessionTTL),
	})
}

func (s *Server) audit(r *http.Request, actorID, action, targetType, targetID string, metadata map[string]any) {
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.RemoteAddr
	}
	if comma := strings.Index(ip, ","); comma >= 0 {
		ip = strings.TrimSpace(ip[:comma])
	}
	_, _ = s.app.Store.CreateAuditEvent(r.Context(), domain.AuditEvent{
		ID: ids.New("audit"), ActorID: actorID, Action: action, TargetType: targetType, TargetID: targetID,
		IP: ip, Metadata: metadata, CreatedAt: time.Now().UTC(),
	})
}

func newToken() (string, error) {
	return auth.NewToken(32)
}
