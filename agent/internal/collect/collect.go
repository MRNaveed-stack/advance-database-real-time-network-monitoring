package collect

import (
	"context"
	"errors"
	"math"
	hostnet "net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
	"rms/shared/telemetry"
)

type Collector interface {
	Snapshot(context.Context, string) (telemetry.Metrics, error)
}

func Interfaces(deviceID string, allowedCIDRs ...string) []telemetry.NetworkInterface {
	interfaces, err := hostnet.Interfaces()
	if err != nil {
		return nil
	}
	now := time.Now().UTC()
	items := make([]telemetry.NetworkInterface, 0, len(interfaces))
	allowed := parsedCIDRs(allowedCIDRs)
	for _, item := range interfaces {
		state := "down"
		if item.Flags&hostnet.FlagUp != 0 {
			state = "up"
		}
		ipAddress := ""
		addresses, _ := item.Addrs()
		for _, address := range addresses {
			ip, _, parseErr := hostnet.ParseCIDR(address.String())
			if parseErr == nil && ip.To4() != nil && !ip.IsLoopback() {
				if len(allowed) > 0 && !matchesAnyCIDR(ip, allowed) {
					continue
				}
				ipAddress = ip.String()
				break
			}
		}
		if len(allowed) > 0 && ipAddress == "" {
			continue
		}
		entry := telemetry.NetworkInterface{
			InterfaceID: deviceID + "-" + item.Name,
			Name:        item.Name,
			MACAddress:  item.HardwareAddr.String(),
			IPAddress:   ipAddress,
			State:       state,
			UpdatedAt:   now,
			Schema:      1,
		}
		items = append(items, entry)
	}
	return items
}

type SystemCollector struct {
	SampleInterval          time.Duration
	ProbeTarget             string
	ProbeTimeout            time.Duration
	InterfaceCIDRs          []string
	DiskPath                string
	mu                      sync.Mutex
	previousIn, previousOut uint64
	previousAt              time.Time
}

func (s *SystemCollector) Snapshot(ctx context.Context, deviceID string) (telemetry.Metrics, error) {
	if deviceID == "" {
		return telemetry.Metrics{}, errors.New("device id is required")
	}
	interval := s.SampleInterval
	if interval <= 0 {
		interval = time.Second
	}
	select {
	case <-ctx.Done():
		return telemetry.Metrics{}, ctx.Err()
	default:
	}
	cpuValues, err := cpu.PercentWithContext(ctx, interval, false)
	if err != nil {
		return telemetry.Metrics{}, err
	}
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return telemetry.Metrics{}, err
	}
	diskPath := s.DiskPath
	if diskPath == "" {
		diskPath = systemVolumePath()
	}
	root, err := disk.UsageWithContext(ctx, diskPath)
	if err != nil {
		return telemetry.Metrics{}, err
	}
	io, err := net.IOCountersWithContext(ctx, true)
	if err != nil {
		return telemetry.Metrics{}, err
	}
	var cpuPct float64
	if len(cpuValues) > 0 {
		cpuPct = cpuValues[0]
	}
	var in, out *float64
	var rx, tx uint64
	matched := false
	allowedNames := allowedInterfaceNames(s.InterfaceCIDRs)
	for _, counter := range io {
		if len(s.InterfaceCIDRs) > 0 {
			if !allowedNames[counter.Name] {
				continue
			}
		}
		matched = true
		rx += counter.BytesRecv
		tx += counter.BytesSent
	}
	if matched {
		s.mu.Lock()
		if !s.previousAt.IsZero() {
			elapsed := time.Since(s.previousAt).Seconds()
			inRate, outRate := rate(rx, s.previousIn, elapsed), rate(tx, s.previousOut, elapsed)
			in, out = &inRate, &outRate
		}
		s.previousIn, s.previousOut, s.previousAt = rx, tx, time.Now()
		s.mu.Unlock()
	}
	metric := telemetry.Metrics{DeviceID: deviceID, Timestamp: time.Now().UTC(), CPUUsage: &cpuPct, MemoryUsage: &vm.UsedPercent, DiskUsage: &root.UsedPercent, BandwidthIn: in, BandwidthOut: out, Schema: 1}
	if s.ProbeTarget != "" {
		latency, loss, availability := probe(ctx, s.ProbeTarget, s.ProbeTimeout)
		metric.LatencyMS = latency
		metric.PacketLoss = loss
		metric.Availability = availability
	}
	return metric, nil
}

func systemVolumePath() string {
	if runtime.GOOS == "windows" {
		drive := strings.TrimSpace(os.Getenv("SystemDrive"))
		if drive == "" {
			drive = "C:"
		}
		return filepath.Clean(drive + `\`)
	}
	return "/"
}

func parsedCIDRs(values []string) []*hostnet.IPNet {
	allowed := make([]*hostnet.IPNet, 0, len(values))
	for _, value := range values {
		_, network, err := hostnet.ParseCIDR(strings.TrimSpace(value))
		if err == nil {
			allowed = append(allowed, network)
		}
	}
	return allowed
}

func matchesAnyCIDR(ip hostnet.IP, allowed []*hostnet.IPNet) bool {
	for _, network := range allowed {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func allowedInterfaceNames(cidrs []string) map[string]bool {
	allowed := parsedCIDRs(cidrs)
	if len(allowed) == 0 {
		return nil
	}
	interfaces, err := hostnet.Interfaces()
	if err != nil {
		return map[string]bool{}
	}
	names := make(map[string]bool)
	for _, item := range interfaces {
		addresses, _ := item.Addrs()
		for _, address := range addresses {
			ip, _, parseErr := hostnet.ParseCIDR(address.String())
			if parseErr == nil && matchesAnyCIDR(ip, allowed) {
				names[item.Name] = true
				break
			}
		}
	}
	return names
}

func rate(current, previous uint64, seconds float64) float64 {
	if seconds <= 0 || current < previous {
		return 0
	}
	v := float64(current-previous) / seconds
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	return v
}

func probe(ctx context.Context, target string, timeout time.Duration) (*float64, *float64, *float64) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := time.Now()
	conn, err := (&hostnet.Dialer{}).DialContext(probeCtx, "tcp", target)
	if err != nil {
		loss, available := 100.0, 0.0
		return nil, &loss, &available
	}
	_ = conn.Close()
	latency, loss, available := float64(time.Since(started).Microseconds())/1000, 0.0, 100.0
	return &latency, &loss, &available
}
