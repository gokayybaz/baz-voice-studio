package sysmon

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
)

type fakeSource struct {
	cpuCalls  int
	cpuErr    error
	diskErr   error
	pressure  *apigen.MemoryPressure
	gpu       *float64
	loadErr   error
	available uint64
}

func (f *fakeSource) CPUPercent(context.Context) (float64, bool, error) {
	f.cpuCalls++
	if f.cpuErr != nil {
		return 0, false, f.cpuErr
	}
	if f.cpuCalls == 1 {
		return 0, false, nil
	}
	return 137.5, true, nil // >100 must be clamped
}
func (f *fakeSource) CPUInfo(context.Context) (string, int, *int) {
	p := 12
	return "Test CPU", 12, &p
}
func (f *fakeSource) LoadAverage(context.Context) (*apigen.LoadAverage, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	return &apigen.LoadAverage{One: 1, Five: 2, Fifteen: 3}, nil
}
func (f *fakeSource) Memory(context.Context) (*mem.VirtualMemoryStat, *mem.SwapMemoryStat, error) {
	return &mem.VirtualMemoryStat{Total: 1000, Available: f.available}, &mem.SwapMemoryStat{Total: 50, Used: 10}, nil
}
func (f *fakeSource) Disk(_ context.Context, path string) (*disk.UsageStat, error) {
	if f.diskErr != nil {
		return nil, f.diskErr
	}
	return &disk.UsageStat{Path: path, Total: 100, Free: 40, UsedPercent: 60}, nil
}
func (f *fakeSource) MemoryPressure() (*apigen.MemoryPressure, string) {
	if f.pressure == nil {
		return nil, "yok"
	}
	return f.pressure, ""
}
func (f *fakeSource) GPUUsage() (*float64, string) {
	if f.gpu == nil {
		return nil, "GPU ölçülemiyor"
	}
	return f.gpu, ""
}

func unavailable(r apigen.Resources) map[string]string {
	out := map[string]string{}
	for _, u := range r.Unavailable {
		out[u.Metric] = u.Reason
	}
	return out
}

func TestSampleNeverInventsValues(t *testing.T) {
	src := &fakeSource{available: 250, diskErr: errors.New("izin yok"), loadErr: errors.New("yok")}
	s := New(src, time.Second, "/veri", slog.New(slog.DiscardHandler))

	first := s.Sample(context.Background())
	if first.Cpu.UsagePercent != nil {
		t.Fatalf("ilk ölçümde CPU kullanımı uydurulmamalı: %v", *first.Cpu.UsagePercent)
	}
	miss := unavailable(first)
	for _, m := range []string{"cpu.usage_percent", "cpu.load_average", "disk", "memory.pressure", "gpu.usage_percent"} {
		if miss[m] == "" {
			t.Errorf("%s için neden bekleniyordu: %v", m, miss)
		}
	}
	if first.Disk != nil || first.Gpu.UsagePercent != nil || first.Memory.Pressure != nil || first.Cpu.LoadAverage != nil {
		t.Fatalf("ölçülemeyen alanlar nil olmalı: %+v", first)
	}

	second := s.Sample(context.Background())
	if second.Cpu.UsagePercent == nil || *second.Cpu.UsagePercent != 100 {
		t.Fatalf("CPU kullanımı 0–100 aralığına sıkıştırılmalı: %v", second.Cpu.UsagePercent)
	}
	if _, ok := unavailable(second)["cpu.usage_percent"]; ok {
		t.Fatal("ikinci ölçümde CPU nedeni kalmamalı")
	}
}

func TestSampleMemoryAndDisk(t *testing.T) {
	warning := apigen.MemoryPressureWarning
	gpu := 42.0
	s := New(&fakeSource{available: 250, pressure: &warning, gpu: &gpu}, 2*time.Second, "/veri", slog.New(slog.DiscardHandler))
	r := s.Sample(context.Background())

	if r.Memory.TotalBytes != 1000 || r.Memory.UsedBytes != 750 || r.Memory.UsedPercent != 75 {
		t.Fatalf("bellek: %+v", r.Memory)
	}
	if r.Memory.SwapUsedBytes != 10 || *r.Memory.Pressure != apigen.MemoryPressureWarning {
		t.Fatalf("takas/baskı: %+v", r.Memory)
	}
	if r.Disk == nil || r.Disk.Path != "/veri" || r.Disk.UsedPercent != 60 {
		t.Fatalf("disk: %+v", r.Disk)
	}
	if r.Gpu.UsagePercent == nil || *r.Gpu.UsagePercent != 42 || r.SampleIntervalMs != 2000 {
		t.Fatalf("gpu/aralık: %+v", r)
	}
	if r.Cpu.Model != "Test CPU" || r.Cpu.LogicalCores != 12 {
		t.Fatalf("cpu: %+v", r.Cpu)
	}
}

func TestSubscribeAndLatest(t *testing.T) {
	s := New(&fakeSource{available: 500}, time.Second, "", slog.New(slog.DiscardHandler))
	if _, ok := s.Latest(); ok {
		t.Fatal("ölçümden önce Latest boş olmalı")
	}
	ch, cancel := s.Subscribe()
	s.Sample(context.Background())
	select {
	case r := <-ch:
		if r.Memory.TotalBytes != 1000 {
			t.Fatalf("beklenmeyen ölçüm: %+v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("abone ölçümü almadı")
	}
	if _, ok := s.Latest(); !ok {
		t.Fatal("Latest dolu olmalı")
	}
	cancel()
	cancel()                       // iki kez çağrılabilir
	s.Sample(context.Background()) // aboneliği kaldırılmış kanala yazmaya çalışmamalı
	if r, _ := s.Latest(); r.Disk != nil {
		t.Fatal("disk yolu verilmediyse disk ölçülmemeli")
	}
}

func TestPressureLevels(t *testing.T) {
	cases := map[uint32]apigen.MemoryPressure{1: apigen.MemoryPressureNormal, 2: apigen.MemoryPressureWarning, 4: apigen.MemoryPressureCritical}
	for level, want := range cases {
		if got, ok := pressureFromLevel(level); !ok || got != want {
			t.Errorf("%d → %q, %v", level, got, ok)
		}
	}
	if _, ok := pressureFromLevel(3); ok {
		t.Error("bilinmeyen düzey reddedilmeli")
	}
}

// Gerçek makinede ölçüm: değerler makul aralıkta ve sözleşmeye uygun olmalı.
func TestHostSourceMeasuresRealMachine(t *testing.T) {
	s := New(nil, 200*time.Millisecond, t.TempDir(), slog.New(slog.DiscardHandler))
	s.Sample(context.Background())
	time.Sleep(250 * time.Millisecond)
	r := s.Sample(context.Background())

	if r.Cpu.UsagePercent == nil || *r.Cpu.UsagePercent < 0 || *r.Cpu.UsagePercent > 100 {
		t.Fatalf("CPU kullanımı ölçülmeliydi: %v (%v)", r.Cpu.UsagePercent, r.Unavailable)
	}
	if r.Cpu.LogicalCores < 1 || r.Memory.TotalBytes <= 0 || r.Memory.AvailableBytes > r.Memory.TotalBytes {
		t.Fatalf("cpu/bellek: %+v %+v", r.Cpu, r.Memory)
	}
	if r.Disk == nil || r.Disk.TotalBytes <= 0 {
		t.Fatalf("disk ölçülmeliydi: %v", r.Unavailable)
	}
	if runtime.GOOS == "darwin" {
		if r.Memory.Pressure == nil {
			t.Fatalf("macOS'ta bellek baskısı okunabilmeli: %v", r.Unavailable)
		}
		if r.Gpu.UsagePercent != nil {
			t.Fatal("macOS'ta GPU kullanımı yetkisiz ölçülemez; değer uydurulmamalı")
		}
	}
	pressure := "yok"
	if r.Memory.Pressure != nil {
		pressure = string(*r.Memory.Pressure)
	}
	t.Logf("CPU %.1f%% · bellek %.1f%% · baskı %s · disk %.1f%%",
		*r.Cpu.UsagePercent, r.Memory.UsedPercent, pressure, r.Disk.UsedPercent)
}
