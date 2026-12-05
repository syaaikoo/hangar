package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangar-panel/hangar/internal/db"
	"github.com/hangar-panel/hangar/internal/engine"
	"github.com/hangar-panel/hangar/internal/templatelib"
)

// serverView is the API representation of a server.
type serverView struct {
	*db.Server
	TemplateName string            `json:"template_name"`
	Env          map[string]string `json:"env"`
	VolumePath   string            `json:"volume_path"`
	Protocol     string            `json:"protocol"`
	ReadOnly     bool              `json:"read_only"`
	Usage        *engine.Stats     `json:"usage,omitempty"`
}

func (a *App) view(sv *db.Server) serverView {
	env := map[string]string{}
	if sv.EnvJSON != "" {
		_ = json.Unmarshal([]byte(sv.EnvJSON), &env)
	}
	tpl := a.Templates.Get(sv.TemplateID)
	name := sv.TemplateID
	proto := "tcp"
	readOnly := false
	if tpl != nil {
		name = tpl.Name
		proto = tpl.Port.Protocol
		readOnly = tpl.ReadOnly
	}
	return serverView{
		Server:       sv,
		TemplateName: name,
		Env:          env,
		VolumePath:   filepath.Join(a.Paths.Volumes, sv.ID),
		Protocol:     proto,
		ReadOnly:     readOnly,
	}
}

func (a *App) volumeDir(id string) string     { return filepath.Join(a.Paths.Volumes, id) }
func (a *App) networkName(id string) string   { return "hangar-" + id }
func (a *App) containerName(id string) string { return "hangar-" + id }

// ---- resource accounting ----

func (a *App) allocated(excludeID string) (cpu float64, memMB int64, err error) {
	servers, err := a.Store.ListServers()
	if err != nil {
		return 0, 0, err
	}
	for _, s := range servers {
		if s.ID == excludeID {
			continue
		}
		cpu += s.CPU
		memMB += s.MemoryMB
	}
	return cpu, memMB, nil
}

func (a *App) checkResources(cpu float64, memMB int64, excludeID string) error {
	res, err := a.Host.Snapshot()
	if err != nil {
		return fmt.Errorf("gagal membaca resource host: %w", err)
	}
	usedCPU, usedMem, err := a.allocated(excludeID)
	if err != nil {
		return err
	}
	if usedCPU+cpu > float64(res.CPUCount)+0.0001 {
		return fmt.Errorf("CPU melebihi kapasitas: diminta %.1f core, sisa %.1f core", cpu, float64(res.CPUCount)-usedCPU)
	}
	availMem := int64(res.MemTotal/1024/1024) - usedMem
	if memMB > availMem {
		return fmt.Errorf("memori melebihi kapasitas: diminta %d MB, sisa %d MB", memMB, availMem)
	}
	return nil
}

// ---- spec assembly ----

func (a *App) buildSpec(sv *db.Server) (*engine.ContainerSpec, error) {
	tpl := a.Templates.Get(sv.TemplateID)
	env := map[string]string{}
	if sv.EnvJSON != "" {
		if err := json.Unmarshal([]byte(sv.EnvJSON), &env); err != nil {
			return nil, err
		}
	}
	spec := &engine.ContainerSpec{
		Name:           a.containerName(sv.ID),
		Image:          sv.Image,
		Env:            env,
		TTY:            sv.TTY,
		User:           "1000:1000",
		HostMount:      a.volumeDir(sv.ID),
		ContainerMount: sv.MountPath,
		PortHost:       sv.Port,
		CPU:            sv.CPU,
		MemoryMB:       sv.MemoryMB,
		PidsLimit:      sv.PidsLimit,
		Network:        a.networkName(sv.ID),
		Labels: map[string]string{
			"hangar.server": sv.ID,
			"hangar.name":   sv.Name,
		},
	}
	if tpl != nil {
		spec.PortContainer = tpl.Port.Container
		spec.Protocol = tpl.Port.Protocol
		spec.Cmd = tpl.Command
		spec.User = tpl.User
		spec.ReadOnly = tpl.ReadOnly
	}
	if spec.PortContainer == 0 {
		spec.PortContainer = sv.Port
	}
	if spec.Protocol == "" {
		spec.Protocol = "tcp"
	}
	return spec, nil
}

// ensureContainer creates the container (and network/volume) if missing.
func (a *App) ensureContainer(ctx context.Context, sv *db.Server) error {
	if sv.ContainerID != "" && a.Engine.HasContainer(ctx, sv.ContainerID) {
		return nil
	}
	if err := os.MkdirAll(a.volumeDir(sv.ID), 0o777); err == nil {
		_ = os.Chmod(a.volumeDir(sv.ID), 0o777)
	}
	if _, err := a.Engine.EnsureNetwork(ctx, a.networkName(sv.ID)); err != nil {
		return fmt.Errorf("gagal menyiapkan jaringan: %w", err)
	}
	spec, err := a.buildSpec(sv)
	if err != nil {
		return err
	}
	id, err := a.Engine.CreateContainer(ctx, spec)
	if err != nil {
		return fmt.Errorf("gagal membuat kontainer: %w", err)
	}
	sv.ContainerID = id
	return a.Store.SetServerContainer(sv.ID, id, "created")
}

// ---- handlers ----

func (a *App) refreshStatus(ctx context.Context, sv *db.Server) {
	if sv.ContainerID == "" {
		if sv.Status != "stopped" {
			_ = a.Store.SetServerStatus(sv.ID, "stopped")
			sv.Status = "stopped"
		}
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if !a.Engine.HasContainer(ctx, sv.ContainerID) {
		_ = a.Store.SetServerContainer(sv.ID, "", "stopped")
		sv.ContainerID = ""
		sv.Status = "stopped"
		return
	}
	st, err := a.Engine.StatusOf(ctx, sv.ContainerID)
	if err != nil {
		return
	}
	sv.Status = st
	_ = a.Store.SetServerStatus(sv.ID, st)
}

func (a *App) handleListServers(w http.ResponseWriter, r *http.Request) {
	servers, err := a.Store.ListServers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	wantUsage := r.URL.Query().Get("usage") == "1"
	views := make([]serverView, len(servers))
	for i, sv := range servers {
		a.refreshStatus(r.Context(), sv)
		views[i] = a.view(sv)
	}
	if wantUsage {
		var wg sync.WaitGroup
		for i := range views {
			sv := views[i].Server
			if sv.ContainerID == "" || sv.Status != "running" {
				continue
			}
			wg.Add(1)
			go func(idx int, containerID string) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				defer cancel()
				if s, err := a.Engine.StatsOnce(ctx, containerID); err == nil {
					views[idx].Usage = s
				}
			}(i, sv.ContainerID)
		}
		wg.Wait()
	}
	writeJSON(w, http.StatusOK, views)
}

func (a *App) handleGetServer(w http.ResponseWriter, r *http.Request) {
	sv, err := a.Store.ServerByID(param(r, "id"))
	if err != nil || sv == nil {
		writeErr(w, http.StatusNotFound, "server tidak ditemukan")
		return
	}
	a.refreshStatus(r.Context(), sv)
	writeJSON(w, http.StatusOK, a.view(sv))
}

type createServerReq struct {
	Name       string            `json:"name"`
	TemplateID string            `json:"template_id"`
	Port       *int              `json:"port"`
	CPU        *float64          `json:"cpu"`
	MemoryMB   *int64            `json:"memory_mb"`
	PidsLimit  *int64            `json:"pids_limit"`
	Env        map[string]string `json:"env"`
}

func (a *App) handleCreateServer(w http.ResponseWriter, r *http.Request) {
	var req createServerReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid: "+err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !validServerName(req.Name) {
		writeErr(w, http.StatusBadRequest, "nama server tidak valid (2-40 karakter)")
		return
	}
	tpl := a.Templates.Get(req.TemplateID)
	if tpl == nil {
		writeErr(w, http.StatusBadRequest, "template tidak ditemukan")
		return
	}
	if existing, _ := a.Store.ServerByName(req.Name); existing != nil {
		writeErr(w, http.StatusConflict, "nama server sudah dipakai")
		return
	}
	// Merge env.
	env := map[string]string{}
	for k, v := range tpl.Env {
		env[k] = v
	}
	for k, v := range req.Env {
		k = strings.TrimSpace(k)
		if k == "" || strings.ContainsAny(k, "=\x00") {
			writeErr(w, http.StatusBadRequest, "nama env tidak valid")
			return
		}
		env[k] = v
	}
	cpu := tpl.CPU
	if req.CPU != nil {
		cpu = *req.CPU
	}
	if cpu <= 0 || cpu > 256 {
		writeErr(w, http.StatusBadRequest, "batas CPU tidak valid")
		return
	}
	mem := tpl.MemoryMB
	if req.MemoryMB != nil {
		mem = *req.MemoryMB
	}
	if mem < 64 || mem > 1024*1024 {
		writeErr(w, http.StatusBadRequest, "batas memori tidak valid (MB)")
		return
	}
	pids := tpl.PidsLimit
	if req.PidsLimit != nil {
		pids = *req.PidsLimit
	}
	if pids < 16 || pids > 100000 {
		writeErr(w, http.StatusBadRequest, "batas PID tidak valid")
		return
	}
	port := tpl.Port.Container
	if req.Port != nil {
		port = *req.Port
	}
	if port < 1 || port > 65535 {
		writeErr(w, http.StatusBadRequest, "port tidak valid")
		return
	}
	// Ensure host port is not already assigned.
	if others, _ := a.Store.ListServers(); others != nil {
		for _, o := range others {
			if o.Port == port {
				writeErr(w, http.StatusConflict, fmt.Sprintf("port host %d sudah dipakai server lain", port))
				return
			}
		}
	}
	if err := a.checkResources(cpu, mem, ""); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	id := newServerID()
	envJSON, _ := json.Marshal(env)
	sv := &db.Server{
		ID:         id,
		Name:       req.Name,
		TemplateID: tpl.ID,
		Image:      tpl.Image,
		Port:       port,
		CPU:        cpu,
		MemoryMB:   mem,
		PidsLimit:  pids,
		EnvJSON:    string(envJSON),
		MountPath:  tpl.MountPath,
		TTY:        tpl.TTY,
		Status:     "stopped",
		Node:       "local",
	}

	// Prepare volume + network, pull image, create container.
	if err := os.MkdirAll(a.volumeDir(id), 0o777); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal membuat volume")
		return
	}
	_ = os.Chmod(a.volumeDir(id), 0o777)

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()

	if _, err := a.Engine.EnsureNetwork(ctx, a.networkName(id)); err != nil {
		a.cleanup(id, false)
		writeErr(w, http.StatusInternalServerError, "gagal menyiapkan jaringan: "+err.Error())
		return
	}
	if err := a.Engine.PullImage(ctx, tpl.Image); err != nil {
		a.cleanup(id, false)
		writeErr(w, http.StatusBadGateway, "gagal menarik image: "+err.Error())
		return
	}
	if err := a.ensureContainer(ctx, sv); err != nil {
		a.cleanup(id, false)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Store.CreateServer(sv); err != nil {
		a.cleanup(id, true)
		writeErr(w, http.StatusInternalServerError, "gagal menyimpan server: "+err.Error())
		return
	}
	a.logActivity(r, "server.create", fmt.Sprintf("server dibuat: %s (%s)", sv.Name, tpl.Name))
	writeJSON(w, http.StatusCreated, a.view(sv))
}

func (a *App) cleanup(id string, removeContainer bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if removeContainer {
		if sv, _ := a.Store.ServerByID(id); sv != nil && sv.ContainerID != "" {
			_ = a.Engine.Remove(ctx, sv.ContainerID)
		}
	}
	_ = a.Engine.RemoveNetwork(ctx, a.networkName(id))
	_ = os.RemoveAll(a.volumeDir(id))
}

func (a *App) loadServer(w http.ResponseWriter, r *http.Request) *db.Server {
	sv, err := a.Store.ServerByID(param(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	if sv == nil {
		writeErr(w, http.StatusNotFound, "server tidak ditemukan")
		return nil
	}
	return sv
}

func (a *App) handleStartServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := a.ensureContainer(ctx, sv); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Engine.Start(ctx, sv.ContainerID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal memulai: "+err.Error())
		return
	}
	_ = a.Store.SetServerStatus(sv.ID, "running")
	a.logActivity(r, "server.start", "server dimulai: "+sv.Name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "running"})
}

func (a *App) handleStopServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if sv.ContainerID != "" && a.Engine.HasContainer(ctx, sv.ContainerID) {
		if err := a.Engine.Stop(ctx, sv.ContainerID); err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal menghentikan: "+err.Error())
			return
		}
	}
	_ = a.Store.SetServerStatus(sv.ID, "stopped")
	a.logActivity(r, "server.stop", "server dihentikan: "+sv.Name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

func (a *App) handleRestartServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := a.ensureContainer(ctx, sv); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.Engine.Restart(ctx, sv.ContainerID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal memulai ulang: "+err.Error())
		return
	}
	_ = a.Store.SetServerStatus(sv.ID, "running")
	a.logActivity(r, "server.restart", "server dimulai ulang: "+sv.Name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "running"})
}

func (a *App) handleKillServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if sv.ContainerID != "" && a.Engine.HasContainer(ctx, sv.ContainerID) {
		if err := a.Engine.Kill(ctx, sv.ContainerID); err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal kill: "+err.Error())
			return
		}
	}
	_ = a.Store.SetServerStatus(sv.ID, "stopped")
	a.logActivity(r, "server.kill", "server di-kill: "+sv.Name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

func (a *App) handleDeleteServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	keepData := r.URL.Query().Get("keep_data") == "true"
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if sv.ContainerID != "" {
		_ = a.Engine.Stop(ctx, sv.ContainerID)
		_ = a.Engine.Remove(ctx, sv.ContainerID)
	}
	_ = a.Engine.RemoveNetwork(ctx, a.networkName(sv.ID))

	// Remove backups (files + records).
	if backups, err := a.Store.ListBackups(sv.ID); err == nil {
		for _, b := range backups {
			_ = os.Remove(b.Path)
			_ = a.Store.DeleteBackup(b.ID)
		}
	}
	if !keepData {
		_ = os.RemoveAll(a.volumeDir(sv.ID))
	}
	if err := a.Store.DeleteServer(sv.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.logActivity(r, "server.delete", "server dihapus: "+sv.Name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleUpdateServer(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	var req struct {
		Name      *string            `json:"name"`
		CPU       *float64           `json:"cpu"`
		MemoryMB  *int64             `json:"memory_mb"`
		PidsLimit *int64             `json:"pids_limit"`
		Port      *int               `json:"port"`
		Env       *map[string]string `json:"env"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	oldName := sv.Name
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if !validServerName(n) {
			writeErr(w, http.StatusBadRequest, "nama server tidak valid")
			return
		}
		if existing, _ := a.Store.ServerByName(n); existing != nil && existing.ID != sv.ID {
			writeErr(w, http.StatusConflict, "nama server sudah dipakai")
			return
		}
		sv.Name = n
	}
	newCPU := sv.CPU
	if req.CPU != nil {
		newCPU = *req.CPU
	}
	newMem := sv.MemoryMB
	if req.MemoryMB != nil {
		newMem = *req.MemoryMB
	}
	newPids := sv.PidsLimit
	if req.PidsLimit != nil {
		newPids = *req.PidsLimit
	}
	newPort := sv.Port
	if req.Port != nil {
		newPort = *req.Port
	}
	if newCPU <= 0 || newMem < 64 || newPids < 16 || newPort < 1 || newPort > 65535 {
		writeErr(w, http.StatusBadRequest, "nilai tidak valid")
		return
	}
	if others, _ := a.Store.ListServers(); others != nil {
		for _, o := range others {
			if o.ID != sv.ID && o.Port == newPort {
				writeErr(w, http.StatusConflict, "port host sudah dipakai")
				return
			}
		}
	}
	if err := a.checkResources(newCPU, newMem, sv.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Env != nil {
		envJSON, _ := json.Marshal(*req.Env)
		sv.EnvJSON = string(envJSON)
	}
	sv.CPU = newCPU
	sv.MemoryMB = newMem
	sv.PidsLimit = newPids
	sv.Port = newPort
	if err := a.Store.UpdateServer(sv); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Recreate if running so limits/env/port take effect.
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	wasRunning := false
	if sv.ContainerID != "" {
		if st, err := a.Engine.StatusOf(ctx, sv.ContainerID); err == nil && st == "running" {
			wasRunning = true
		}
		_ = a.Engine.Stop(ctx, sv.ContainerID)
		_ = a.Engine.Remove(ctx, sv.ContainerID)
		_ = a.Store.SetServerContainer(sv.ID, "", "stopped")
		sv.ContainerID = ""
	}
	if wasRunning {
		if err := a.ensureContainer(ctx, sv); err == nil {
			_ = a.Engine.Start(ctx, sv.ContainerID)
			_ = a.Store.SetServerStatus(sv.ID, "running")
		}
	}
	a.logActivity(r, "server.update", fmt.Sprintf("server diubah: %s -> %s", oldName, sv.Name))
	sv2, _ := a.Store.ServerByID(sv.ID)
	writeJSON(w, http.StatusOK, a.view(sv2))
}

// Helpers used by other files.

func parseIntDefault(s string, def int) int {
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return def
}

func safeJoinUnder(base, rel string) (string, error) {
	base = filepath.Clean(base)
	p := filepath.Join(base, filepath.Clean("/"+rel))
	if p != base && !strings.HasPrefix(p, base+string(os.PathSeparator)) {
		return "", fmt.Errorf("path tidak aman")
	}
	return p, nil
}

var _ = templatelib.Template{}
