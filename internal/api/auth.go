package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/hangar-panel/hangar/internal/auth"
	"github.com/hangar-panel/hangar/internal/db"
)

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	users, _ := a.Store.CountUsers()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"version":     a.Cfg.Version,
		"needs_setup": users == 0,
		"data_dir":    a.Cfg.DataDir,
		"docker":      a.Engine.Status(r.Context()),
	})
}

func (a *App) handleSetupState(w http.ResponseWriter, r *http.Request) {
	users, err := a.Store.CountUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needs_setup": users == 0})
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *App) handleSetup(w http.ResponseWriter, r *http.Request) {
	users, err := a.Store.CountUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if users > 0 {
		writeErr(w, http.StatusConflict, "setup sudah selesai")
		return
	}
	var req credentials
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !validUsername(req.Username) {
		writeErr(w, http.StatusBadRequest, "username 3-32 karakter (huruf, angka, . _ -)")
		return
	}
	if !validPassword(req.Password) {
		writeErr(w, http.StatusBadRequest, "kata sandi minimal 8 karakter")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := &db.User{
		ID:           "usr_" + randomID(8),
		Username:     req.Username,
		PasswordHash: hash,
		Role:         "admin",
	}
	if err := a.Store.CreateUser(u); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal membuat admin")
		return
	}
	token, err := auth.NewToken(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Store.CreateSession(token, u.ID, time.Now().Add(sessionTTL)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, token, a.Cfg.Secure)
	a.logActivity(r, "setup", "admin awal dibuat: "+u.Username)
	writeJSON(w, http.StatusCreated, u)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	u, err := a.Store.UserByUsername(strings.TrimSpace(req.Username))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if u == nil || auth.VerifyPassword(req.Password, u.PasswordHash) != nil {
		// Constant-ish response to avoid user enumeration.
		writeErr(w, http.StatusUnauthorized, "username atau kata sandi salah")
		return
	}
	token, err := auth.NewToken(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Store.CreateSession(token, u.ID, time.Now().Add(sessionTTL)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, token, a.Cfg.Secure)
	_ = a.Store.LogActivity(u.ID, u.Username, "login", "masuk")
	writeJSON(w, http.StatusOK, u)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		_ = a.Store.DeleteSession(c.Value)
	}
	clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, userFrom(r))
}

func (a *App) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	if u == nil || auth.VerifyPassword(req.Current, u.PasswordHash) != nil {
		writeErr(w, http.StatusBadRequest, "kata sandi saat ini salah")
		return
	}
	if !validPassword(req.New) {
		writeErr(w, http.StatusBadRequest, "kata sandi baru minimal 8 karakter")
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Store.UpdateUserPassword(u.ID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "user.password", "kata sandi diubah")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- users (admin) ----

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.Store.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (a *App) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !validUsername(req.Username) {
		writeErr(w, http.StatusBadRequest, "username 3-32 karakter (huruf, angka, . _ -)")
		return
	}
	if !validPassword(req.Password) {
		writeErr(w, http.StatusBadRequest, "kata sandi minimal 8 karakter")
		return
	}
	role, ok := normalizeRole(req.Role)
	if !ok {
		writeErr(w, http.StatusBadRequest, "peran tidak valid")
		return
	}
	if existing, _ := a.Store.UserByUsername(req.Username); existing != nil {
		writeErr(w, http.StatusConflict, "username sudah dipakai")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := &db.User{ID: "usr_" + randomID(8), Username: req.Username, PasswordHash: hash, Role: role}
	if err := a.Store.CreateUser(u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "user.create", "pengguna dibuat: "+u.Username+" ("+role+")")
	writeJSON(w, http.StatusCreated, u)
}

func (a *App) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	target, err := a.Store.UserByID(param(r, "id"))
	if err != nil || target == nil {
		writeErr(w, http.StatusNotFound, "pengguna tidak ditemukan")
		return
	}
	var req struct {
		Role     *string `json:"role"`
		Password *string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	if req.Role != nil {
		role, ok := normalizeRole(*req.Role)
		if !ok {
			writeErr(w, http.StatusBadRequest, "peran tidak valid")
			return
		}
		if target.Role == "admin" && role != "admin" {
			if last, _ := a.isLastAdmin(target.ID); last {
				writeErr(w, http.StatusBadRequest, "tidak bisa menurunkan admin terakhir")
				return
			}
		}
		if err := a.Store.UpdateUserRole(target.ID, role); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if req.Password != nil {
		if !validPassword(*req.Password) {
			writeErr(w, http.StatusBadRequest, "kata sandi minimal 8 karakter")
			return
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := a.Store.UpdateUserPassword(target.ID, hash); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	a.logActivity(r, "user.update", "pengguna diubah: "+target.Username)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := param(r, "id")
	me := userFrom(r)
	if me != nil && me.ID == id {
		writeErr(w, http.StatusBadRequest, "tidak bisa menghapus akun sendiri")
		return
	}
	target, err := a.Store.UserByID(id)
	if err != nil || target == nil {
		writeErr(w, http.StatusNotFound, "pengguna tidak ditemukan")
		return
	}
	if target.Role == "admin" {
		if last, _ := a.isLastAdmin(target.ID); last {
			writeErr(w, http.StatusBadRequest, "tidak bisa menghapus admin terakhir")
			return
		}
	}
	if err := a.Store.DeleteUser(target.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "user.delete", "pengguna dihapus: "+target.Username)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) isLastAdmin(excludeID string) (bool, error) {
	users, err := a.Store.ListUsers()
	if err != nil {
		return false, err
	}
	admins := 0
	for _, u := range users {
		if u.Role == "admin" && u.ID != excludeID {
			admins++
		}
	}
	return admins == 0, nil
}

var errNotFound = errors.New("tidak ditemukan")
