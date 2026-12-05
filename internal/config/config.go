package config

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config holds runtime configuration. Everything can be supplied via env vars
// or command-line flags; no config file is required.
type Config struct {
	Addr       string
	DataDir    string
	DockerHost string
	Secure     bool // mark session cookie Secure (HTTPS)
	Version    string
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Load parses flags (overriding env) and returns a Config.
func Load(version string) (*Config, error) {
	cfg := &Config{Version: version}

	flag.StringVar(&cfg.Addr, "addr", env("HANGAR_ADDR", ":8080"), "HTTP listen address")
	flag.StringVar(&cfg.DataDir, "data-dir", env("HANGAR_DATA_DIR", "./data"), "data directory")
	flag.StringVar(&cfg.DockerHost, "docker-host", env("DOCKER_HOST", ""), "Docker daemon endpoint (auto-detected when empty)")
	flag.BoolVar(&cfg.Secure, "secure-cookie", strings.EqualFold(env("HANGAR_SECURE_COOKIE", "false"), "true"), "mark session cookie Secure (use behind HTTPS)")
	flag.Parse()

	abs, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	cfg.DataDir = abs

	cfg.DockerHost = resolveDockerHost(cfg.DockerHost)
	return cfg, nil
}

// resolveDockerHost picks a sensible default socket per platform.
func resolveDockerHost(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if runtime.GOOS == "windows" {
		return "npipe:////./pipe/docker_engine"
	}
	if _, err := os.Stat("/var/run/docker.sock"); err == nil {
		return "unix:///var/run/docker.sock"
	}
	// common alternative socket locations
	for _, p := range []string{
		"/run/docker.sock",
		filepath.Join(os.Getenv("HOME"), ".docker", "run", "docker.sock"),
		filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "docker.sock"),
	} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return "unix://" + p
		}
	}
	return "unix:///var/run/docker.sock"
}

// Paths bundles the well-known directories inside DataDir.
type Paths struct {
	DB        string
	Volumes   string
	Backups   string
	Templates string
}

func (c *Config) Paths() Paths {
	return Paths{
		DB:        filepath.Join(c.DataDir, "hangar.db"),
		Volumes:   filepath.Join(c.DataDir, "volumes"),
		Backups:   filepath.Join(c.DataDir, "backups"),
		Templates: filepath.Join(c.DataDir, "templates"),
	}
}
