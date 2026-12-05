package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hangar-panel/hangar/internal/backup"
	"github.com/hangar-panel/hangar/internal/db"
)

var reBackupName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 _.-]{0,60}$`)

func (a *App) handleListBackups(w http.ResponseWriter, r *http.Request) {
	serverID := r.URL.Query().Get("server_id")
	items, err := a.Store.ListBackups(serverID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (a *App) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = decodeJSON(r, &req) // body is optional
	name := strings.TrimSpace(req.Name)
	if name != "" && !reBackupName.MatchString(name) {
		writeErr(w, http.StatusBadRequest, "nama cadangan tidak valid")
		return
	}
	if name == "" {
		name = "backup-" + time.Now().Format("20060102-150405")
	}
	dir := filepath.Join(a.Paths.Backups, sv.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := "bkp_" + randomID(8)
	dest := filepath.Join(dir, id+".tar.gz")

	vol := a.volumeDir(sv.ID)
	if _, err := os.Stat(vol); err != nil {
		writeErr(w, http.StatusBadRequest, "volume server tidak ditemukan")
		return
	}
	size, err := backup.Create(vol, dest)
	if err != nil {
		_ = os.Remove(dest)
		writeErr(w, http.StatusInternalServerError, "gagal membuat cadangan: "+err.Error())
		return
	}
	b := &db.Backup{ID: id, ServerID: sv.ID, Name: name, Path: dest, Size: size}
	if err := a.Store.CreateBackup(b); err != nil {
		_ = os.Remove(dest)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "backup.create", fmt.Sprintf("%s -> %s (%s)", sv.Name, name, humanBytes(uint64(size))))
	writeJSON(w, http.StatusCreated, b)
}

func (a *App) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	b, err := a.Store.BackupByID(param(r, "id"))
	if err != nil || b == nil {
		writeErr(w, http.StatusNotFound, "cadangan tidak ditemukan")
		return
	}
	sv, err := a.Store.ServerByID(b.ServerID)
	if err != nil || sv == nil {
		writeErr(w, http.StatusNotFound, "server tidak ditemukan")
		return
	}
	if _, err := os.Stat(b.Path); err != nil {
		writeErr(w, http.StatusNotFound, "berkas cadangan hilang")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if sv.ContainerID != "" {
		if st, err := a.Engine.StatusOf(ctx, sv.ContainerID); err == nil && st == "running" {
			_ = a.Engine.Stop(ctx, sv.ContainerID)
			_ = a.Store.SetServerStatus(sv.ID, "stopped")
		}
	}
	vol := a.volumeDir(sv.ID)
	if err := backup.Restore(b.Path, vol); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal memulihkan: "+err.Error())
		return
	}
	_ = os.Chmod(vol, 0o777)
	a.logActivity(r, "backup.restore", fmt.Sprintf("%s <- %s", sv.Name, b.Name))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	b, err := a.Store.BackupByID(param(r, "id"))
	if err != nil || b == nil {
		writeErr(w, http.StatusNotFound, "cadangan tidak ditemukan")
		return
	}
	f, err := os.Open(b.Path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "berkas cadangan hilang")
		return
	}
	defer f.Close()
	info, _ := f.Stat()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", b.Name+".tar.gz"))
	http.ServeContent(w, r, b.Name+".tar.gz", info.ModTime(), f)
}

func (a *App) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	b, err := a.Store.BackupByID(param(r, "id"))
	if err != nil || b == nil {
		writeErr(w, http.StatusNotFound, "cadangan tidak ditemukan")
		return
	}
	_ = os.Remove(b.Path)
	if err := a.Store.DeleteBackup(b.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "backup.delete", "cadangan dihapus: "+b.Name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
