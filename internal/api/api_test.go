package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hangar-panel/hangar/internal/api"
	"github.com/hangar-panel/hangar/internal/config"
	"github.com/hangar-panel/hangar/internal/db"
	"github.com/hangar-panel/hangar/internal/engine"
	"github.com/hangar-panel/hangar/internal/host"
	"github.com/hangar-panel/hangar/internal/templatelib"
)

type testEnv struct {
	ts    *httptest.Server
	store *db.Store
	data  string
	http  *http.Client
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	data := t.TempDir()
	cfg := &config.Config{Addr: ":0", DataDir: data, DockerHost: "unix:///tmp/hangar-no-docker.sock", Version: "test"}
	paths := cfg.Paths()
	for _, d := range []string{paths.Volumes, paths.Backups, paths.Templates} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	store, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	tmpl, err := templatelib.Load(paths.Templates)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := engine.New(cfg.DockerHost)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })
	hp := host.NewProvider(data)
	app := api.New(cfg, store, eng, tmpl, hp)
	ts := httptest.NewServer(app.Router())
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	return &testEnv{ts: ts, store: store, data: data, http: client}
}

func (e *testEnv) do(t *testing.T, method, path string, body any, wantStatus int) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, resp.StatusCode, wantStatus, raw)
	}
	out := map[string]any{}
	if len(raw) > 0 && strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (e *testEnv) doRaw(t *testing.T, method, path string, body any) (int, string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.ts.URL+path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestAuthAndSetupFlow(t *testing.T) {
	e := newTestEnv(t)

	st := e.do(t, http.MethodGet, "/api/setup", nil, http.StatusOK)
	if st["needs_setup"] != true {
		t.Fatalf("expected needs_setup true, got %v", st)
	}

	// Unauthenticated access is rejected.
	e.do(t, http.MethodGet, "/api/servers", nil, http.StatusUnauthorized)

	// Weak password rejected.
	e.do(t, http.MethodPost, "/api/setup", map[string]string{"username": "admin", "password": "short"}, http.StatusBadRequest)

	// Valid setup creates admin + session cookie.
	e.do(t, http.MethodPost, "/api/setup", map[string]string{"username": "admin", "password": "supersecret1"}, http.StatusCreated)
	me := e.do(t, http.MethodGet, "/api/me", nil, http.StatusOK)
	if me["username"] != "admin" || me["role"] != "admin" {
		t.Fatalf("unexpected me: %v", me)
	}

	// Setup cannot run twice.
	e.do(t, http.MethodPost, "/api/setup", map[string]string{"username": "x", "password": "supersecret1"}, http.StatusConflict)

	// Logout then wrong password then correct password.
	e.do(t, http.MethodPost, "/api/logout", nil, http.StatusOK)
	e.do(t, http.MethodGet, "/api/me", nil, http.StatusUnauthorized)
	e.do(t, http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "wrongpass1"}, http.StatusUnauthorized)
	e.do(t, http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "supersecret1"}, http.StatusOK)
	e.do(t, http.MethodGet, "/api/me", nil, http.StatusOK)
}

func TestServerValidationAndFiles(t *testing.T) {
	e := newTestEnv(t)
	e.do(t, http.MethodPost, "/api/setup", map[string]string{"username": "admin", "password": "supersecret1"}, http.StatusCreated)

	// Templates present.
	req, _ := http.NewRequest(http.MethodGet, e.ts.URL+"/api/templates", nil)
	resp, err := e.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var templates []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&templates)
	resp.Body.Close()
	if len(templates) < 4 {
		t.Fatalf("expected at least 4 templates, got %d", len(templates))
	}

	// Unknown template.
	e.do(t, http.MethodPost, "/api/servers", map[string]any{"name": "bad", "template_id": "nope"}, http.StatusBadRequest)
	// Excessive resources must be refused (no Docker needed).
	e.do(t, http.MethodPost, "/api/servers", map[string]any{
		"name": "toobig", "template_id": "nodejs", "cpu": 9999, "memory_mb": 512, "pids_limit": 128,
	}, http.StatusBadRequest)

	// Insert a server record directly (bypass Docker) to exercise file & backup APIs.
	sv := &db.Server{
		ID: "srv_test1", Name: "test-one", TemplateID: "nodejs", Image: "node:lts-alpine",
		Port: 30000, CPU: 1, MemoryMB: 512, PidsLimit: 128, EnvJSON: "{}", MountPath: "/app",
		Status: "stopped", Node: "local",
	}
	if err := e.store.CreateServer(sv); err != nil {
		t.Fatal(err)
	}
	vol := filepath.Join(e.data, "volumes", sv.ID)
	if err := os.MkdirAll(vol, 0o777); err != nil {
		t.Fatal(err)
	}

	// Path traversal via API must be rejected.
	for _, evil := range []string{"../../etc/passwd", "a/../../x", "..\\..\\win"} {
		code, _ := e.doRaw(t, http.MethodPut, "/api/servers/srv_test1/files/content?path="+evil, map[string]string{"content": "pwn"})
		if code != http.StatusBadRequest {
			t.Fatalf("traversal %q: got %d want 400", evil, code)
		}
	}
	if _, err := os.Stat(filepath.Join(e.data, "etc", "passwd")); err == nil {
		t.Fatal("traversal wrote outside volume")
	}

	// Legit write + read.
	e.do(t, http.MethodPut, "/api/servers/srv_test1/files/content?path=hello.txt", map[string]string{"content": "halo"}, http.StatusOK)
	got := e.do(t, http.MethodGet, "/api/servers/srv_test1/files/content?path=hello.txt", nil, http.StatusOK)
	if got["content"] != "halo" {
		t.Fatalf("read content: %v", got)
	}
	// Listing.
	e.do(t, http.MethodGet, "/api/servers/srv_test1/files?path=", nil, http.StatusOK)

	// Backup create + list + restore.
	bk := e.do(t, http.MethodPost, "/api/servers/srv_test1/backups", map[string]string{"name": "test-backup"}, http.StatusCreated)
	id, _ := bk["id"].(string)
	if id == "" {
		t.Fatalf("backup id missing: %v", bk)
	}
	e.do(t, http.MethodGet, "/api/backups?server_id=srv_test1", nil, http.StatusOK)
	e.do(t, http.MethodPost, "/api/backups/"+id+"/restore", nil, http.StatusOK)

	// Delete server cleans everything.
	e.do(t, http.MethodDelete, "/api/servers/srv_test1", nil, http.StatusOK)
	e.do(t, http.MethodGet, "/api/servers/srv_test1", nil, http.StatusNotFound)
}

func TestUsersAdminOnly(t *testing.T) {
	e := newTestEnv(t)
	e.do(t, http.MethodPost, "/api/setup", map[string]string{"username": "admin", "password": "supersecret1"}, http.StatusCreated)
	// Create a normal user.
	e.do(t, http.MethodPost, "/api/users", map[string]string{"username": "bob", "password": "bobsecret1", "role": "user"}, http.StatusCreated)
	// Cannot delete self.
	me := e.do(t, http.MethodGet, "/api/me", nil, http.StatusOK)
	id := me["id"].(string)
	e.do(t, http.MethodDelete, "/api/users/"+id, nil, http.StatusBadRequest)
}
