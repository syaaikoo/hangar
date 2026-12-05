package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/docker/docker/pkg/stdcopy"
	"github.com/gorilla/websocket"

	"github.com/hangar-panel/hangar/internal/db"
)

// wsWriter serialises writes to a websocket connection.
type wsWriter struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func (w *wsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := w.c.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *wsWriter) json(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func (a *App) upgrade(w http.ResponseWriter, r *http.Request) (*websocket.Conn, bool) {
	c, err := a.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, false
	}
	return c, true
}

// releaseMemorySoon returns freed heap pages to the OS shortly after a
// long-lived WebSocket session ends, keeping the panel's idle RSS low.
func releaseMemorySoon() {
	memMu.Lock()
	defer memMu.Unlock()
	if memTimer != nil {
		memTimer.Stop()
	}
	memTimer = time.AfterFunc(2*time.Second, func() { debug.FreeOSMemory() })
}

var (
	memMu    sync.Mutex
	memTimer *time.Timer
)

func (a *App) handleConsoleWS(w http.ResponseWriter, r *http.Request) {
	sv, err := a.Store.ServerByID(param(r, "id"))
	if err != nil || sv == nil {
		http.Error(w, "server tidak ditemukan", http.StatusNotFound)
		return
	}
	c, ok := a.upgrade(w, r)
	if !ok {
		return
	}
	defer c.Close()
	defer releaseMemorySoon()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	out := &wsWriter{c: c}

	if sv.ContainerID == "" {
		_ = out.json(map[string]string{"type": "system", "data": "Server belum pernah dijalankan."})
		return
	}
	st, err := a.Engine.StatusOf(ctx, sv.ContainerID)
	if err != nil || st != "running" {
		_ = out.json(map[string]string{"type": "system", "data": "Server tidak berjalan. Mulai server untuk membuka konsol."})
		return
	}

	// Historical logs first.
	if rc, _, lerr := a.Engine.Logs(ctx, sv.ContainerID, 300, sv.TTY); lerr == nil {
		if sv.TTY {
			_, _ = io.Copy(out, rc)
		} else {
			_, _ = stdcopy.StdCopy(out, out, rc)
		}
		rc.Close()
	}

	// Attach for live output + stdin.
	attach, err := a.Engine.Attach(ctx, sv.ContainerID)
	if err != nil {
		// Fall back to read-only live logs.
		rc, ferr := a.Engine.FollowLogs(ctx, sv.ContainerID, 0)
		if ferr != nil {
			_ = out.json(map[string]string{"type": "system", "data": "Gagal membuka konsol: " + err.Error()})
			return
		}
		defer rc.Close()
		_ = out.json(map[string]string{"type": "system", "data": "Konsol hanya-baca (attach gagal): " + err.Error()})
		if sv.TTY {
			_, _ = io.Copy(out, rc)
		} else {
			_, _ = stdcopy.StdCopy(out, out, rc)
		}
		return
	}
	defer attach.Close()

	// Output pump.
	go func() {
		if sv.TTY {
			_, _ = io.Copy(out, attach.Reader)
		} else {
			_, _ = stdcopy.StdCopy(out, out, attach.Reader)
		}
		cancel()
	}()

	// Input loop.
	c.SetReadLimit(64 << 10)
	_ = c.SetReadDeadline(time.Now().Add(70 * time.Second))
	c.SetPongHandler(func(string) error { return c.SetReadDeadline(time.Now().Add(70 * time.Second)) })
	pingDone := make(chan struct{})
	defer close(pingDone)
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-pingDone:
				return
			case <-t.C:
				if err := c.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					return
				}
			}
		}
	}()

	for {
		_, msg, err := c.ReadMessage()
		if err != nil {
			return
		}
		line := string(msg)
		if len(line) == 0 || line[len(line)-1] != '\n' {
			line += "\n"
		}
		if _, err := attach.Conn.Write([]byte(line)); err != nil {
			return
		}
	}
}

func (a *App) handleStatsWS(w http.ResponseWriter, r *http.Request) {
	sv, err := a.Store.ServerByID(param(r, "id"))
	if err != nil || sv == nil {
		http.Error(w, "server tidak ditemukan", http.StatusNotFound)
		return
	}
	c, ok := a.upgrade(w, r)
	if !ok {
		return
	}
	defer c.Close()
	defer releaseMemorySoon()
	out := &wsWriter{c: c}

	// Detect client disconnect.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()

	send := func() bool {
		status := "stopped"
		var stats *engineStats
		if sv.ContainerID != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			if st, err := a.Engine.StatusOf(ctx, sv.ContainerID); err == nil {
				status = st
			}
			if status == "running" {
				if s, err := a.Engine.StatsOnce(ctx, sv.ContainerID); err == nil {
					stats = &engineStats{
						CPUPercent: round2(s.CPUPercent),
						MemUsed:    s.MemUsed,
						MemLimit:   s.MemLimit,
						NetRx:      s.NetRx,
						NetTx:      s.NetTx,
						Pids:       s.Pids,
					}
				}
			}
			cancel()
		}
		return out.json(map[string]any{"type": "stats", "status": status, "stats": stats}) == nil
	}

	if !send() {
		return
	}
	t := time.NewTicker(1500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-r.Context().Done():
			return
		case <-t.C:
			if !send() {
				return
			}
		}
	}
}

type engineStats struct {
	CPUPercent float64 `json:"cpu_percent"`
	MemUsed    uint64  `json:"mem_used"`
	MemLimit   uint64  `json:"mem_limit"`
	NetRx      uint64  `json:"net_rx"`
	NetTx      uint64  `json:"net_tx"`
	Pids       uint64  `json:"pids"`
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

var _ = db.Server{}
