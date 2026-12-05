package templatelib

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed defaults/*.yaml
var defaultsFS embed.FS

// Port describes a published container port.
type Port struct {
	Container int    `yaml:"container" json:"container"`
	Protocol  string `yaml:"protocol" json:"protocol"` // tcp|udp
}

// Template is a server blueprint loaded from YAML.
type Template struct {
	ID          string            `yaml:"id" json:"id"`
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description" json:"description"`
	Category    string            `yaml:"category" json:"category"`
	Image       string            `yaml:"image" json:"image"`
	Port        Port              `yaml:"port" json:"port"`
	CPU         float64           `yaml:"cpu" json:"cpu"`
	MemoryMB    int64             `yaml:"memory_mb" json:"memory_mb"`
	PidsLimit   int64             `yaml:"pids_limit" json:"pids_limit"`
	Env         map[string]string `yaml:"env" json:"env"`
	Command     []string          `yaml:"command" json:"command"`
	MountPath   string            `yaml:"mount_path" json:"mount_path"`
	TTY         bool              `yaml:"tty" json:"tty"`
	User        string            `yaml:"user" json:"user"` // default 1000:1000 (non-root)
	ReadOnly    bool              `yaml:"read_only" json:"read_only"`
}

// Library holds all known templates keyed by id.
type Library struct {
	templates map[string]*Template
}

// Load reads embedded defaults, then merges user templates from dir (same id overrides).
func Load(dir string) (*Library, error) {
	lib := &Library{templates: map[string]*Template{}}

	entries, err := defaultsFS.ReadDir("defaults")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := defaultsFS.ReadFile("defaults/" + e.Name())
		if err != nil {
			return nil, err
		}
		t, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		lib.templates[t.ID] = t
	}

	// User overrides / additions.
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				t, err := parse(data)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
				}
				lib.templates[t.ID] = t
			}
		}
	}
	return lib, nil
}

func parse(data []byte) (*Template, error) {
	t := &Template{}
	if err := yaml.Unmarshal(data, t); err != nil {
		return nil, err
	}
	normalize(t)
	if err := validate(t); err != nil {
		return nil, err
	}
	return t, nil
}

func normalize(t *Template) {
	if t.Port.Protocol == "" {
		t.Port.Protocol = "tcp"
	}
	if t.MountPath == "" {
		t.MountPath = "/data"
	}
	if t.User == "" {
		t.User = "1000:1000"
	}
	if t.PidsLimit <= 0 {
		t.PidsLimit = 256
	}
	if t.CPU <= 0 {
		t.CPU = 1
	}
	if t.MemoryMB <= 0 {
		t.MemoryMB = 1024
	}
	if t.Env == nil {
		t.Env = map[string]string{}
	}
}

func validate(t *Template) error {
	if t.ID == "" || t.Name == "" || t.Image == "" {
		return fmt.Errorf("template requires id, name and image")
	}
	if t.Port.Container < 0 || t.Port.Container > 65535 {
		return fmt.Errorf("invalid port for template %s", t.ID)
	}
	if t.Port.Protocol != "tcp" && t.Port.Protocol != "udp" {
		return fmt.Errorf("invalid protocol for template %s", t.ID)
	}
	return nil
}

func (l *Library) Get(id string) *Template { return l.templates[id] }

func (l *Library) List() []*Template {
	out := make([]*Template, 0, len(l.templates))
	for _, t := range l.templates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
