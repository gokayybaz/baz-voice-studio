// Package sysmon samples host resources (CPU, memory, disk) at a fixed
// interval and keeps the latest snapshot for the API and the SSE stream.
//
// A value that cannot be measured is never estimated: the field is nil and the
// reason is listed in Resources.Unavailable.
package sysmon

import (
	"context"
	"log/slog"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
)

// DefaultInterval is the sampling period.
const DefaultInterval = 2 * time.Second

// Source reads raw measurements. The default implementation uses gopsutil;
// tests substitute a fake.
type Source interface {
	// CPUPercent returns usage since the previous call. ok is false on the first call.
	CPUPercent(ctx context.Context) (percent float64, ok bool, err error)
	CPUInfo(ctx context.Context) (model string, logical int, physical *int)
	LoadAverage(ctx context.Context) (*apigen.LoadAverage, error)
	Memory(ctx context.Context) (*mem.VirtualMemoryStat, *mem.SwapMemoryStat, error)
	Disk(ctx context.Context, path string) (*disk.UsageStat, error)
	// MemoryPressure returns nil with a reason when the platform does not report it.
	MemoryPressure() (*apigen.MemoryPressure, string)
	// GPUUsage returns nil with a reason when it cannot be measured.
	GPUUsage() (*float64, string)
}

// Sampler periodically measures resources and fans snapshots out to subscribers.
type Sampler struct {
	src      Source
	interval time.Duration
	diskPath string
	logger   *slog.Logger

	mu     sync.RWMutex
	latest apigen.Resources
	subs   map[chan apigen.Resources]struct{}

	// static CPU information, read once
	cpuModel    string
	logical     int
	physical    *int
	initialized bool
}

// New creates a sampler. diskPath selects the file system whose usage is reported.
func New(src Source, interval time.Duration, diskPath string, logger *slog.Logger) *Sampler {
	if src == nil {
		src = HostSource{}
	}
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Sampler{src: src, interval: interval, diskPath: diskPath, logger: logger, subs: map[chan apigen.Resources]struct{}{}}
}

// Interval returns the sampling period.
func (s *Sampler) Interval() time.Duration { return s.interval }

// Run samples until ctx ends. The first snapshot is taken immediately.
func (s *Sampler) Run(ctx context.Context) {
	s.Sample(ctx)
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Sample(ctx)
		}
	}
}

// Latest returns the most recent snapshot (zero value before the first sample).
func (s *Sampler) Latest() (apigen.Resources, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.latest, !s.latest.MeasuredAt.IsZero()
}

// Subscribe delivers every new snapshot until cancel is called. Slow
// subscribers miss snapshots rather than block the sampler.
func (s *Sampler) Subscribe() (<-chan apigen.Resources, func()) {
	ch := make(chan apigen.Resources, 1)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subs, ch)
			s.mu.Unlock()
		})
	}
}

// Sample takes one measurement, stores it and notifies subscribers.
func (s *Sampler) Sample(ctx context.Context) apigen.Resources {
	if !s.initialized {
		s.cpuModel, s.logical, s.physical = s.src.CPUInfo(ctx)
		s.initialized = true
	}
	r := s.measure(ctx)

	s.mu.Lock()
	s.latest = r
	for ch := range s.subs {
		select {
		case ch <- r:
		default: // subscriber busy: it will get the next one
		}
	}
	s.mu.Unlock()
	return r
}

func (s *Sampler) measure(ctx context.Context) apigen.Resources {
	var unavailable []apigen.UnavailableMetric
	miss := func(metric, reason string) {
		unavailable = append(unavailable, apigen.UnavailableMetric{Metric: metric, Reason: reason})
	}
	warn := func(what string, err error) {
		s.logger.WarnContext(ctx, "kaynak ölçümü başarısız", slog.String("metric", what), slog.Any("error", err))
	}

	r := apigen.Resources{
		MeasuredAt:       time.Now().UTC(),
		SampleIntervalMs: int(s.interval / time.Millisecond),
		Cpu: apigen.CpuStats{
			Model:         s.cpuModel,
			LogicalCores:  max(s.logical, 1),
			PhysicalCores: s.physical,
		},
	}

	if pct, ok, err := s.src.CPUPercent(ctx); err != nil {
		warn("cpu.usage_percent", err)
		miss("cpu.usage_percent", "İşlemci kullanımı okunamadı.")
	} else if !ok {
		miss("cpu.usage_percent", "İlk ölçüm aralığı henüz dolmadı.")
	} else {
		v := clampPercent(pct)
		r.Cpu.UsagePercent = &v
	}

	if la, err := s.src.LoadAverage(ctx); err != nil {
		miss("cpu.load_average", "Bu platform yük ortalaması sağlamıyor.")
	} else {
		r.Cpu.LoadAverage = la
	}

	if vm, sw, err := s.src.Memory(ctx); err != nil {
		warn("memory", err)
		miss("memory", "Bellek bilgisi okunamadı.")
	} else {
		used := toInt64(vm.Total) - toInt64(vm.Available)
		r.Memory = apigen.MemoryStats{
			TotalBytes:     toInt64(vm.Total),
			AvailableBytes: toInt64(vm.Available),
			UsedBytes:      max(used, 0),
			UsedPercent:    percentOf(used, toInt64(vm.Total)),
		}
		if sw != nil {
			r.Memory.SwapTotalBytes = toInt64(sw.Total)
			r.Memory.SwapUsedBytes = toInt64(sw.Used)
		}
	}
	if p, reason := s.src.MemoryPressure(); p != nil {
		r.Memory.Pressure = p
	} else {
		miss("memory.pressure", reason)
	}

	if s.diskPath != "" {
		if du, err := s.src.Disk(ctx, s.diskPath); err != nil {
			warn("disk", err)
			miss("disk", "Disk kullanımı okunamadı.")
		} else {
			r.Disk = &apigen.DiskStats{
				Path:        du.Path,
				TotalBytes:  toInt64(du.Total),
				FreeBytes:   toInt64(du.Free),
				UsedPercent: clampPercent(du.UsedPercent),
			}
		}
	}

	if g, reason := s.src.GPUUsage(); g != nil {
		r.Gpu.UsagePercent = g
	} else {
		miss("gpu.usage_percent", reason)
	}

	if unavailable == nil {
		unavailable = []apigen.UnavailableMetric{}
	}
	r.Unavailable = unavailable
	return r
}

func clampPercent(v float64) float64 { return min(max(v, 0), 100) }

// toInt64 converts a byte count, saturating instead of overflowing.
func toInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func percentOf(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return clampPercent(float64(part) / float64(total) * 100)
}

// HostSource reads the real machine through gopsutil.
type HostSource struct{}

var cpuPrimed sync.Once

// CPUPercent implements Source. gopsutil compares against the previous call, so
// the first call only primes the counters.
func (HostSource) CPUPercent(ctx context.Context) (float64, bool, error) {
	first := false
	cpuPrimed.Do(func() { first = true })
	v, err := cpu.PercentWithContext(ctx, 0, false)
	if err != nil {
		return 0, false, err
	}
	if first || len(v) == 0 {
		return 0, false, nil
	}
	return v[0], true, nil
}

// CPUInfo implements Source.
func (HostSource) CPUInfo(ctx context.Context) (string, int, *int) {
	model := runtime.GOARCH
	if infos, err := cpu.InfoWithContext(ctx); err == nil && len(infos) > 0 && infos[0].ModelName != "" {
		model = infos[0].ModelName
	}
	logical, err := cpu.CountsWithContext(ctx, true)
	if err != nil || logical < 1 {
		logical = runtime.NumCPU()
	}
	var physical *int
	if n, err := cpu.CountsWithContext(ctx, false); err == nil && n > 0 {
		physical = &n
	}
	return model, logical, physical
}

// LoadAverage implements Source.
func (HostSource) LoadAverage(ctx context.Context) (*apigen.LoadAverage, error) {
	a, err := load.AvgWithContext(ctx)
	if err != nil {
		return nil, err
	}
	return &apigen.LoadAverage{One: a.Load1, Five: a.Load5, Fifteen: a.Load15}, nil
}

// Memory implements Source.
func (HostSource) Memory(ctx context.Context) (*mem.VirtualMemoryStat, *mem.SwapMemoryStat, error) {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	sw, err := mem.SwapMemoryWithContext(ctx)
	if err != nil {
		sw = nil
	}
	return vm, sw, nil
}

// Disk implements Source.
func (HostSource) Disk(ctx context.Context, path string) (*disk.UsageStat, error) {
	return disk.UsageWithContext(ctx, path)
}

// MemoryPressure implements Source (platform specific, see pressure_*.go).
func (HostSource) MemoryPressure() (*apigen.MemoryPressure, string) { return memoryPressure() }

// GPUUsage implements Source (platform specific, see pressure_*.go).
func (HostSource) GPUUsage() (*float64, string) { return nil, gpuUnavailableReason() }
