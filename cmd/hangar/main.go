package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/hangar-panel/hangar/internal/api"
	"github.com/hangar-panel/hangar/internal/auth"
	"github.com/hangar-panel/hangar/internal/config"
	"github.com/hangar-panel/hangar/internal/db"
	"github.com/hangar-panel/hangar/internal/engine"
	"github.com/hangar-panel/hangar/internal/host"
	"github.com/hangar-panel/hangar/internal/templatelib"
)

var version = "1.0.0"

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[hangar] ")

	tuneMemory()

	cfg, err := config.Load(version)
	if err != nil {
		log.Fatalf("konfigurasi: %v", err)
	}
	paths := cfg.Paths()
	for _, dir := range []string{cfg.DataDir, paths.Volumes, paths.Backups, paths.Templates} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatalf("gagal membuat direktori %s: %v", dir, err)
		}
	}

	store, err := db.Open(paths.DB)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()
	_ = store.PurgeExpiredSessions()

	tmpl, err := templatelib.Load(paths.Templates)
	if err != nil {
		log.Fatalf("template: %v", err)
	}

	eng, err := engine.New(cfg.DockerHost)
	if err != nil {
		log.Printf("Docker client gagal (%v), mencoba endpoint default", err)
		eng, err = engine.New("")
		if err != nil {
			log.Fatalf("Docker client: %v", err)
		}
	}
	defer eng.Close()

	hp := host.NewProvider(cfg.DataDir)

	// Optional first-admin bootstrap via environment (useful for automation).
	bootstrapAdmin(store, cfg)

	app := api.New(cfg, store, eng, tmpl, hp)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Router(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       90 * time.Second,
		// No WriteTimeout: long-lived WebSocket consoles need it unset.
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		log.Printf("Hangar %s mendengarkan di %s (data: %s)", version, cfg.Addr, cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server HTTP: %v", err)
		}
	}()

	<-stop
	log.Print("mematikan...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func bootstrapAdmin(store *db.Store, cfg *config.Config) {
	users, err := store.CountUsers()
	if err != nil || users > 0 {
		return
	}
	username := strings.TrimSpace(os.Getenv("HANGAR_ADMIN_USER"))
	password := os.Getenv("HANGAR_ADMIN_PASSWORD")
	if username == "" || len(password) < 8 {
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return
	}
	u := &db.User{ID: "usr_" + randomHex(8), Username: username, PasswordHash: hash, Role: "admin"}
	if err := store.CreateUser(u); err != nil {
		log.Printf("bootstrap admin gagal: %v", err)
		return
	}
	_ = store.LogActivity(u.ID, u.Username, "setup", "admin dibuat dari environment")
	log.Printf("admin awal dibuat dari environment: %s", username)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// tuneMemory keeps the idle footprint of the panel small and predictable.
// Both knobs can still be overridden with the standard Go environment vars.
func tuneMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(40)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(96 << 20)
	}
}
