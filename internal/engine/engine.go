package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/jsonmessage"
	"github.com/docker/go-connections/nat"
)

// Engine wraps the Docker SDK client for the operations Hangar needs.
type Engine struct {
	cli *client.Client
}

// New connects to the Docker daemon at host.
func New(host string) (*Engine, error) {
	opts := []client.Opt{client.WithAPIVersionNegotiation()}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	} else {
		opts = append(opts, client.FromEnv)
	}
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, err
	}
	return &Engine{cli: cli}, nil
}

func (e *Engine) Close() error { return e.cli.Close() }

// DockerStatus describes daemon availability for the UI.
type DockerStatus struct {
	Connected         bool   `json:"connected"`
	Version           string `json:"version"`
	APIVersion        string `json:"api_version"`
	Host              string `json:"host"`
	Containers        int    `json:"containers"`
	ContainersRunning int    `json:"containers_running"`
	Error             string `json:"error,omitempty"`
}

func (e *Engine) Status(ctx context.Context) DockerStatus {
	st := DockerStatus{Host: e.cli.DaemonHost()}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ping, err := e.cli.Ping(ctx)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Connected = true
	st.APIVersion = ping.APIVersion
	if info, err := e.cli.Info(ctx); err == nil {
		st.Version = info.ServerVersion
		st.Containers = info.Containers
		st.ContainersRunning = info.ContainersRunning
	}
	return st
}

func (e *Engine) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := e.cli.Ping(ctx)
	return err
}

// PullImage pulls an image from a public registry, blocking until finished.
func (e *Engine) PullImage(ctx context.Context, ref string) error {
	rc, err := e.cli.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return err
	}
	defer rc.Close()
	// Drain the progress stream; jsonmessage surfaces registry errors.
	return jsonmessage.DisplayJSONMessagesStream(rc, io.Discard, 0, false, nil)
}

// EnsureNetwork creates a dedicated private bridge network if missing.
func (e *Engine) EnsureNetwork(ctx context.Context, name string) (string, error) {
	nets, err := e.cli.NetworkList(ctx, network.ListOptions{})
	if err == nil {
		for _, n := range nets {
			if n.Name == name {
				return n.ID, nil
			}
		}
	}
	resp, err := e.cli.NetworkCreate(ctx, name, network.CreateOptions{
		Driver: "bridge",
		Labels: map[string]string{"hangar.managed": "true"},
	})
	if err != nil {
		return "", err
	}
	return resp.ID, nil
}

func (e *Engine) RemoveNetwork(ctx context.Context, name string) error {
	return e.cli.NetworkRemove(ctx, name)
}

// ContainerSpec is the security-hardened description of a server container.
type ContainerSpec struct {
	Name           string
	Image          string
	Env            map[string]string
	Cmd            []string
	TTY            bool
	User           string
	WorkingDir     string
	HostMount      string
	ContainerMount string
	PortHost       int
	PortContainer  int
	Protocol       string
	CPU            float64
	MemoryMB       int64
	PidsLimit      int64
	Network        string
	ReadOnly       bool
	Labels         map[string]string
}

func envSlice(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// ValidateSpec performs defensive checks before touching the daemon.
func ValidateSpec(s *ContainerSpec) error {
	if strings.TrimSpace(s.Image) == "" {
		return fmt.Errorf("image wajib diisi")
	}
	if s.ContainerMount == "" || !strings.HasPrefix(s.ContainerMount, "/") {
		return fmt.Errorf("mount container harus path absolut")
	}
	if s.PortContainer < 0 || s.PortContainer > 65535 {
		return fmt.Errorf("port kontainer tidak valid")
	}
	if s.PortHost < 0 || s.PortHost > 65535 {
		return fmt.Errorf("port host tidak valid")
	}
	if s.Protocol != "tcp" && s.Protocol != "udp" {
		return fmt.Errorf("protokol tidak valid")
	}
	if s.CPU <= 0 || s.MemoryMB <= 0 || s.PidsLimit <= 0 {
		return fmt.Errorf("batas resource tidak valid")
	}
	for k := range s.Env {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return fmt.Errorf("nama env tidak valid: %q", k)
		}
	}
	return nil
}

// CreateContainer creates (but does not start) a hardened container.
func (e *Engine) CreateContainer(ctx context.Context, s *ContainerSpec) (string, error) {
	if err := ValidateSpec(s); err != nil {
		return "", err
	}
	if s.User == "" {
		s.User = "1000:1000"
	}
	if s.Protocol == "" {
		s.Protocol = "tcp"
	}
	if s.Labels == nil {
		s.Labels = map[string]string{}
	}
	s.Labels["hangar.managed"] = "true"

	exposed := nat.PortSet{}
	portBindings := nat.PortMap{}
	if s.PortContainer > 0 {
		p, err := nat.NewPort(s.Protocol, strconv.Itoa(s.PortContainer))
		if err != nil {
			return "", err
		}
		exposed[p] = struct{}{}
		hostPort := ""
		if s.PortHost > 0 {
			hostPort = strconv.Itoa(s.PortHost)
		}
		portBindings[p] = []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: hostPort}}
	}

	var binds []string
	if s.HostMount != "" {
		binds = append(binds, s.HostMount+":"+s.ContainerMount)
	}

	pids := s.PidsLimit
	memBytes := s.MemoryMB * 1024 * 1024
	initTrue := true
	cfg := &container.Config{
		Image:        s.Image,
		Env:          envSlice(s.Env),
		Cmd:          s.Cmd,
		Tty:          s.TTY,
		OpenStdin:    true,
		StdinOnce:    false,
		User:         s.User,
		WorkingDir:   s.WorkingDir,
		ExposedPorts: exposed,
		Labels:       s.Labels,
		Hostname:     sanitizeHostname(s.Name),
	}
	hostCfg := &container.HostConfig{
		Binds:          binds,
		PortBindings:   portBindings,
		NetworkMode:    container.NetworkMode(s.Network),
		CapDrop:        []string{"ALL"},
		SecurityOpt:    []string{"no-new-privileges:true"},
		ReadonlyRootfs: s.ReadOnly,
		AutoRemove:     false,
		Init:           &initTrue,
		Resources: container.Resources{
			NanoCPUs:   int64(s.CPU * 1e9),
			Memory:     memBytes,
			MemorySwap: memBytes, // no swap
			PidsLimit:  &pids,
		},
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			s.Network: {},
		},
	}
	resp, err := e.cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, s.Name)
	if err != nil {
		return "", err
	}
	return resp.ID, nil
}

func sanitizeHostname(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	h := strings.Trim(b.String(), "-")
	if len(h) > 63 {
		h = h[:63]
	}
	if h == "" {
		h = "hangar"
	}
	return h
}

func (e *Engine) Start(ctx context.Context, id string) error {
	return e.cli.ContainerStart(ctx, id, container.StartOptions{})
}

func (e *Engine) Stop(ctx context.Context, id string) error {
	timeout := 20
	return e.cli.ContainerStop(ctx, id, container.StopOptions{Timeout: &timeout})
}

func (e *Engine) Restart(ctx context.Context, id string) error {
	timeout := 20
	return e.cli.ContainerRestart(ctx, id, container.StopOptions{Timeout: &timeout})
}

func (e *Engine) Kill(ctx context.Context, id string) error {
	return e.cli.ContainerKill(ctx, id, "SIGKILL")
}

func (e *Engine) Remove(ctx context.Context, id string) error {
	return e.cli.ContainerRemove(ctx, id, container.RemoveOptions{Force: true, RemoveVolumes: false})
}

// Inspect returns the raw container inspect response.
func (e *Engine) Inspect(ctx context.Context, id string) (container.InspectResponse, error) {
	return e.cli.ContainerInspect(ctx, id)
}

// Status returns a normalized status string.
func (e *Engine) StatusOf(ctx context.Context, id string) (string, error) {
	info, err := e.cli.ContainerInspect(ctx, id)
	if err != nil {
		return "", err
	}
	if info.State == nil {
		return "stopped", nil
	}
	if info.State.Running {
		if info.State.Restarting {
			return "starting", nil
		}
		return "running", nil
	}
	if info.State.Paused {
		return "paused", nil
	}
	if info.State.Status == "created" {
		return "created", nil
	}
	return "stopped", nil
}

// HasContainer reports whether the container still exists.
func (e *Engine) HasContainer(ctx context.Context, id string) bool {
	if id == "" {
		return false
	}
	_, err := e.cli.ContainerInspect(ctx, id)
	return err == nil
}

// Logs streams historical logs (non-follow) decoded to plain text.
func (e *Engine) Logs(ctx context.Context, id string, tail int, tty bool) (io.ReadCloser, bool, error) {
	rc, err := e.cli.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     false,
		Tail:       strconv.Itoa(tail),
		Timestamps: false,
	})
	return rc, tty, err
}

// FollowLogs streams live logs (follow=true) decoded to plain text.
func (e *Engine) FollowLogs(ctx context.Context, id string, tail int) (io.ReadCloser, error) {
	return e.cli.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     true,
		Tail:       strconv.Itoa(tail),
		Timestamps: false,
	})
}

// Attach opens a bidirectional stream to the container's stdio.
func (e *Engine) Attach(ctx context.Context, id string) (types.HijackedResponse, error) {
	return e.cli.ContainerAttach(ctx, id, container.AttachOptions{
		Stream: true,
		Stdin:  true,
		Stdout: true,
		Stderr: true,
	})
}

// Stats is a UI-friendly stats snapshot.
type Stats struct {
	CPUPercent float64 `json:"cpu_percent"`
	MemUsed    uint64  `json:"mem_used"`
	MemLimit   uint64  `json:"mem_limit"`
	NetRx      uint64  `json:"net_rx"`
	NetTx      uint64  `json:"net_tx"`
	Pids       uint64  `json:"pids"`
}

// StatsOnce fetches a single stats sample.
func (e *Engine) StatsOnce(ctx context.Context, id string) (*Stats, error) {
	rc, err := e.cli.ContainerStatsOneShot(ctx, id)
	if err != nil {
		return nil, err
	}
	defer rc.Body.Close()
	var raw container.StatsResponse
	if err := json.NewDecoder(rc.Body).Decode(&raw); err != nil {
		return nil, err
	}
	return computeStats(&raw), nil
}

func computeStats(s *container.StatsResponse) *Stats {
	out := &Stats{}
	// CPU percentage, per Docker CLI's formula.
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage - s.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(s.CPUStats.SystemUsage - s.PreCPUStats.SystemUsage)
	online := float64(s.CPUStats.OnlineCPUs)
	if online == 0 {
		online = float64(len(s.CPUStats.CPUUsage.PercpuUsage))
	}
	if online == 0 {
		online = 1
	}
	if sysDelta > 0 && cpuDelta > 0 {
		out.CPUPercent = (cpuDelta / sysDelta) * online * 100.0
	}
	usage := s.MemoryStats.Usage
	if v, ok := s.MemoryStats.Stats["inactive_file"]; ok && v < usage {
		usage -= v
	} else if v, ok := s.MemoryStats.Stats["cache"]; ok && v < usage {
		usage -= v
	}
	out.MemUsed = usage
	out.MemLimit = s.MemoryStats.Limit
	out.Pids = s.PidsStats.Current
	for _, n := range s.Networks {
		out.NetRx += n.RxBytes
		out.NetTx += n.TxBytes
	}
	return out
}

// ListManaged returns IDs of containers labeled hangar.managed.
func (e *Engine) ListManaged(ctx context.Context) ([]container.Summary, error) {
	return e.cli.ContainerList(ctx, container.ListOptions{All: true})
}
