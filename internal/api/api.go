package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"

	"github.com/hangar-panel/hangar/internal/config"
	"github.com/hangar-panel/hangar/internal/db"
	"github.com/hangar-panel/hangar/internal/engine"
	"github.com/hangar-panel/hangar/internal/host"
	"github.com/hangar-panel/hangar/internal/templatelib"
	"github.com/hangar-panel/hangar/web"
)

const sessionCookie = "hangar_session"
const sessionTTL = 7 * 24 * time.Hour

// App carries all dependencies for HTTP handlers.
type App struct {
	Cfg       *config.Config
	Store     *db.Store
	Engine    *engine.Engine
	Templates *templatelib.Library
	Host      *host.Provider
	Paths     config.Paths
	upgrader  websocket.Upgrader
}

func New(cfg *config.Config, store *db.Store, eng *engine.Engine, tmpl *templatelib.Library, hp *host.Provider) *App {
	return &App{
		Cfg:       cfg,
		Store:     store,
		Engine:    eng,
		Templates: tmpl,
		Host:      hp,
		Paths:     cfg.Paths(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     sameOriginWS,
		},
	}
}

func sameOriginWS(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

type ctxKey int

const userKey ctxKey = 1

func userFrom(r *http.Request) *db.User {
	if u, ok := r.Context().Value(userKey).(*db.User); ok {
		return u
	}
	return nil
}

// Router builds the full HTTP routing table.
func (a *App) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", a.handleHealth)
		r.Get("/setup", a.handleSetupState)
		r.Post("/setup", a.handleSetup)
		r.Post("/login", a.handleLogin)
		r.Post("/logout", a.handleLogout)

		r.Group(func(r chi.Router) {
			r.Use(a.requireAuth)
			r.Get("/me", a.handleMe)
			r.Post("/me/password", a.handleChangePassword)
			r.Get("/templates", a.handleTemplates)
			r.Get("/host/resources", a.handleHostResources)
			r.Get("/dashboard", a.handleDashboard)
			r.Get("/activity", a.handleActivity)

			r.Get("/servers", a.handleListServers)
			r.Post("/servers", a.handleCreateServer)
			r.Get("/servers/{id}", a.handleGetServer)
			r.Patch("/servers/{id}", a.handleUpdateServer)
			r.Delete("/servers/{id}", a.handleDeleteServer)
			r.Post("/servers/{id}/start", a.handleStartServer)
			r.Post("/servers/{id}/stop", a.handleStopServer)
			r.Post("/servers/{id}/restart", a.handleRestartServer)
			r.Post("/servers/{id}/kill", a.handleKillServer)

			r.Get("/servers/{id}/console", a.handleConsoleWS)
			r.Get("/servers/{id}/stats", a.handleStatsWS)

			r.Get("/servers/{id}/files", a.handleFileList)
			r.Get("/servers/{id}/files/content", a.handleFileRead)
			r.Put("/servers/{id}/files/content", a.handleFileWrite)
			r.Post("/servers/{id}/files/upload", a.handleFileUpload)
			r.Post("/servers/{id}/files/mkdir", a.handleFileMkdir)
			r.Post("/servers/{id}/files/rename", a.handleFileRename)
			r.Delete("/servers/{id}/files", a.handleFileDelete)

			r.Get("/backups", a.handleListBackups)
			r.Post("/servers/{id}/backups", a.handleCreateBackup)
			r.Post("/backups/{id}/restore", a.handleRestoreBackup)
			r.Get("/backups/{id}/download", a.handleDownloadBackup)
			r.Delete("/backups/{id}", a.handleDeleteBackup)

			r.Group(func(r chi.Router) {
				r.Use(a.requireAdmin)
				r.Get("/users", a.handleListUsers)
				r.Post("/users", a.handleCreateUser)
				r.Patch("/users/{id}", a.handleUpdateUser)
				r.Delete("/users/{id}", a.handleDeleteUser)
			})
		})
	})

	r.NotFound(a.staticHandler)
	r.Get("/*", a.staticHandler)
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; connect-src 'self' ws: wss:; script-src 'self'; frame-ancestors 'none'")
		// Same-origin check for state-changing requests (CSRF defence in depth).
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" {
				if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "origin tidak diizinkan", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func param(r *http.Request, name string) string { return chi.URLParam(r, name) }

// ---- auth middleware ----

func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			writeErr(w, http.StatusUnauthorized, "belum masuk")
			return
		}
		user, err := a.Store.SessionUser(c.Value)
		if err != nil || user == nil {
			clearCookie(w)
			writeErr(w, http.StatusUnauthorized, "sesi tidak valid")
			return
		}
		ctx := context.WithValue(r.Context(), userKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if u == nil || u.Role != "admin" {
			writeErr(w, http.StatusForbidden, "butuh peran admin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func setSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   int(sessionTTL / time.Second),
	})
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (a *App) logActivity(r *http.Request, action, detail string) {
	u := userFrom(r)
	if u != nil {
		_ = a.Store.LogActivity(u.ID, u.Username, action, detail)
	} else {
		_ = a.Store.LogActivity("", "", action, detail)
	}
}

var errBadRequest = errors.New("permintaan tidak valid")

// staticHandler serves the embedded SPA with history fallback.
func (a *App) staticHandler(w http.ResponseWriter, r *http.Request) {
	sub, err := web.DistFS()
	if err != nil {
		http.Error(w, "aset UI tidak tersedia", http.StatusInternalServerError)
		return
	}
	serveSPA(sub, w, r)
}
