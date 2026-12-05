package api

import (
	"net/http"
	"strconv"
)

func (a *App) handleTemplates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.Templates.List())
}

func (a *App) handleActivity(w http.ResponseWriter, r *http.Request) {
	limit := parseIntDefault(r.URL.Query().Get("limit"), 100)
	items, err := a.Store.ListActivity(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type resourceSummary struct {
	Host           any     `json:"host"`
	AllocatedCPU   float64 `json:"allocated_cpu"`
	AllocatedMemMB int64   `json:"allocated_mem_mb"`
	FreeCPU        float64 `json:"free_cpu"`
	FreeMemMB      int64   `json:"free_mem_mb"`
	Docker         any     `json:"docker"`
}

func (a *App) handleHostResources(w http.ResponseWriter, r *http.Request) {
	res, err := a.Host.Snapshot()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cpu, mem, _ := a.allocated("")
	totalMemMB := int64(res.MemTotal / 1024 / 1024)
	writeJSON(w, http.StatusOK, resourceSummary{
		Host:           res,
		AllocatedCPU:   cpu,
		AllocatedMemMB: mem,
		FreeCPU:        float64(res.CPUCount) - cpu,
		FreeMemMB:      totalMemMB - mem,
		Docker:         a.Engine.Status(r.Context()),
	})
}

type dashboard struct {
	ServersTotal   int     `json:"servers_total"`
	ServersRunning int     `json:"servers_running"`
	ServersStopped int     `json:"servers_stopped"`
	PlayersOnline  int     `json:"players_online"`
	NodesOnline    int     `json:"nodes_online"`
	Host           any     `json:"host"`
	Docker         any     `json:"docker"`
	AllocatedCPU   float64 `json:"allocated_cpu"`
	AllocatedMemMB int64   `json:"allocated_mem_mb"`
	Recent         []any   `json:"recent_activity"`
}

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request) {
	servers, err := a.Store.ListServers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	running, stopped := 0, 0
	cpu, mem := 0.0, int64(0)
	for _, sv := range servers {
		a.refreshStatus(r.Context(), sv)
		if sv.Status == "running" {
			running++
		} else {
			stopped++
		}
		cpu += sv.CPU
		mem += sv.MemoryMB
	}
	res, _ := a.Host.Snapshot()
	act, _ := a.Store.ListActivity(8)
	recent := make([]any, 0, len(act))
	for _, x := range act {
		recent = append(recent, x)
	}
	docker := a.Engine.Status(r.Context())
	nodesOnline := 0
	if docker.Connected {
		nodesOnline = 1
	}
	writeJSON(w, http.StatusOK, dashboard{
		ServersTotal:   len(servers),
		ServersRunning: running,
		ServersStopped: stopped,
		NodesOnline:    nodesOnline,
		Host:           res,
		Docker:         docker,
		AllocatedCPU:   cpu,
		AllocatedMemMB: mem,
		Recent:         recent,
	})
}

var _ = strconv.Itoa
