package host

import (
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

// Resources is a snapshot of the host machine.
type Resources struct {
	CPUCount     int     `json:"cpu_count"`
	CPUPercent   float64 `json:"cpu_percent"`
	MemTotal     uint64  `json:"mem_total"`
	MemUsed      uint64  `json:"mem_used"`
	MemAvailable uint64  `json:"mem_available"`
	DiskTotal    uint64  `json:"disk_total"`
	DiskUsed     uint64  `json:"disk_used"`
	DiskFree     uint64  `json:"disk_free"`
	UpdatedAt    string  `json:"updated_at"`
}

// Provider caches host resource readings.
type Provider struct {
	dataDir string

	mu        sync.Mutex
	last      *Resources
	lastAt    time.Time
	prevTotal uint64
	prevIdle  uint64
}

func NewProvider(dataDir string) *Provider {
	return &Provider{dataDir: dataDir}
}

// Snapshot returns current usage. CPU percent is computed between calls.
func (p *Provider) Snapshot() (*Resources, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	counts, err := cpu.Counts(true)
	if err != nil || counts == 0 {
		counts = 1
	}

	// CPU percent over the interval since the last poll.
	perc, err := cpu.Percent(0, false)
	if err != nil || len(perc) == 0 {
		perc = []float64{0}
	}

	vm, err := mem.VirtualMemory()
	if err != nil {
		return nil, err
	}

	du, err := disk.Usage(p.dataDir)
	if err != nil || du == nil {
		// Fall back to root filesystem.
		du, _ = disk.Usage("/")
	}

	r := &Resources{
		CPUCount:     counts,
		CPUPercent:   round1(perc[0]),
		MemTotal:     vm.Total,
		MemUsed:      vm.Used,
		MemAvailable: vm.Available,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	if du != nil {
		r.DiskTotal = du.Total
		r.DiskUsed = du.Used
		r.DiskFree = du.Free
	}
	p.last = r
	p.lastAt = time.Now()
	return r, nil
}

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}
