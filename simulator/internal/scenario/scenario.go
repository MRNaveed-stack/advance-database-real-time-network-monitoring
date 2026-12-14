package scenario

import (
	"math/rand/v2"
	"rms/shared/telemetry"
	"sync"
	"time"
)

type state struct {
	cpu, memory, disk, latency float64
}

type Generator struct {
	mu    sync.Mutex
	state map[string]state
}

func NewGenerator() *Generator { return &Generator{state: map[string]state{}} }

func Valid(name string) bool {
	switch name {
	case "normal", "cpu_spike", "memory_spike", "disk_spike", "latency_spike", "packet_loss_storm", "availability_drop", "device_down", "cascade_failure":
		return true
	default:
		return false
	}
}
func Sample(name, deviceID string, at time.Time) (telemetry.Metrics, []telemetry.LogRecord) {
	return NewGenerator().Sample(name, deviceID, at)
}

func (g *Generator) Sample(name, deviceID string, at time.Time) (telemetry.Metrics, []telemetry.LogRecord) {
	g.mu.Lock()
	defer g.mu.Unlock()
	values, exists := g.state[deviceID]
	if !exists {
		values = state{cpu: 35 + rand.Float64()*12, memory: 42 + rand.Float64()*15, disk: 38 + rand.Float64()*14, latency: 24 + rand.Float64()*18}
	}
	values.cpu = clamp(values.cpu+(rand.Float64()-0.5)*8, 15, 78)
	values.memory = clamp(values.memory+(rand.Float64()-0.5)*3, 28, 82)
	values.disk = clamp(values.disk+(rand.Float64()-0.5)*1.2, 20, 78)
	values.latency = clamp(values.latency+(rand.Float64()-0.5)*12, 8, 180)
	g.state[deviceID] = values
	cpu, memory, disk, latency := values.cpu, values.memory, values.disk, values.latency
	bandwidthIn := 90000 + rand.Float64()*180000
	bandwidthOut := 70000 + rand.Float64()*150000
	loss := 0.0
	availability := 100.0
	switch name {
	case "cpu_spike":
		cpu = 96
	case "memory_spike":
		memory = 97
	case "disk_spike":
		disk = 98
	case "latency_spike":
		latency = 1200
	case "packet_loss_storm":
		loss = 12
	case "availability_drop", "device_down":
		availability = 0
	case "cascade_failure":
		cpu = 99
		memory = 97
		disk = 98
		latency = 1200
		loss = 12
		availability = 0
	}
	m := telemetry.Metrics{DeviceID: deviceID, Timestamp: at.UTC(), CPUUsage: &cpu, MemoryUsage: &memory, DiskUsage: &disk, BandwidthIn: &bandwidthIn, BandwidthOut: &bandwidthOut, LatencyMS: &latency, PacketLoss: &loss, Availability: &availability, Schema: 1}
	var logs []telemetry.LogRecord
	if name == "cascade_failure" || name == "device_down" {
		message := "simulated cascade failure"
		if name == "device_down" {
			message = "simulated device availability dropped"
		}
		logs = []telemetry.LogRecord{{Timestamp: at.UTC(), Source: "app", Severity: "critical", Message: message, Schema: 1}}
	}
	return m, logs
}

func clamp(value, minimum, maximum float64) float64 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
