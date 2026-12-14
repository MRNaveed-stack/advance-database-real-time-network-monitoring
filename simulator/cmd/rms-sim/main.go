package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	sharedship "rms/shared/ship"
	"rms/shared/telemetry"
	scenarios "rms/simulator/internal/scenario"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	base := strings.TrimRight(os.Getenv("RMS_API_URL"), "/")
	token := os.Getenv("RMS_INGEST_TOKEN")
	if base == "" || token == "" {
		logger.Error("RMS_API_URL and RMS_INGEST_TOKEN are required")
		os.Exit(2)
	}
	interval := 15 * time.Second
	if raw := os.Getenv("RMS_POLL_INTERVAL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second {
			logger.Error("RMS_POLL_INTERVAL must be at least 1s")
			os.Exit(2)
		}
		interval = d
	}
	metricInterval := interval
	if raw := os.Getenv("RMS_METRIC_INTERVAL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second {
			logger.Error("RMS_METRIC_INTERVAL must be at least 1s")
			os.Exit(2)
		}
		metricInterval = d
	}
	scenarioName := os.Getenv("RMS_SCENARIO")
	if scenarioName == "" {
		scenarioName = "normal"
	}
	if !scenarios.Valid(scenarioName) {
		logger.Error("unsupported RMS_SCENARIO")
		os.Exit(2)
	}
	devices := []telemetry.Device{
		{DeviceID: "router-01", Name: "Core Router", DeviceType: "router", SourceType: "simulated", Hostname: "router-01", Tags: []string{"core", "production"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8777, 19.0760}}, Schema: 1},
		{DeviceID: "switch-01", Name: "Floor Switch", DeviceType: "switch", SourceType: "simulated", Hostname: "switch-01", Tags: []string{"edge", "floor-1"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8810, 19.0780}}, Schema: 1},
		{DeviceID: "server-01", Name: "API Server", DeviceType: "server", SourceType: "simulated", Hostname: "server-01", Tags: []string{"app", "production"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8740, 19.0735}}, Schema: 1},
		{DeviceID: "demo-router-01", Name: "Demo Core Router", DeviceType: "router", SourceType: "simulated", Hostname: "demo-router-01", Tags: []string{"simulated", "demo", "core"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8777, 19.0760}}, Status: "degraded", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
		{DeviceID: "demo-switch-01", Name: "Demo Floor Switch", DeviceType: "switch", SourceType: "simulated", Hostname: "demo-switch-01", Tags: []string{"simulated", "demo", "edge"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8810, 19.0780}}, Status: "degraded", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
		{DeviceID: "demo-server-01", Name: "Demo Application Server", DeviceType: "server", SourceType: "simulated", Hostname: "demo-server-01", Tags: []string{"simulated", "demo", "app"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8740, 19.0735}}, Status: "down", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
		{DeviceID: "demo-router-02", Name: "Demo Backup Router", DeviceType: "router", SourceType: "simulated", Hostname: "demo-router-02", Tags: []string{"simulated", "demo", "backup"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{73.8567, 18.5204}}, Status: "degraded", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
		{DeviceID: "demo-switch-02", Name: "Demo Backup Switch", DeviceType: "switch", SourceType: "simulated", Hostname: "demo-switch-02", Tags: []string{"simulated", "demo", "edge"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{73.8590, 18.5220}}, Status: "degraded", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
		{DeviceID: "demo-server-02", Name: "Demo Reporting Server", DeviceType: "server", SourceType: "simulated", Hostname: "demo-server-02", Tags: []string{"simulated", "demo", "reporting"}, Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{73.8530, 18.5180}}, Status: "up", DemoSeed: telemetry.DemoSeedMarker, Schema: 1},
	}
	devices = append(devices, bulkDevices()...)
	client := sharedship.Client{BaseURL: base, Token: token, Attempts: 3}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	registered := make([]bool, len(devices))
	lastMetricAt := make([]time.Time, len(devices))
	linksRegistered := false
	generator := scenarios.NewGenerator()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	send := func() {
		for i, device := range devices {
			if !registered[i] {
				registration, _ := json.Marshal(device)
				if err := client.Post(ctx, "/api/v1/devices/register", registration); err != nil {
					logger.Warn("simulator registration failed", "device", device.DeviceID, "error", err)
					continue
				}
				registered[i] = true
			} else {
				// Registration is also the simulator heartbeat; it refreshes lastSeenAt
				// without storing another metric sample or touching interface records.
				heartbeat, _ := json.Marshal(device)
				if err := client.Post(ctx, "/api/v1/devices/register", heartbeat); err != nil {
					registered[i] = false
					logger.Warn("simulator heartbeat failed", "device", device.DeviceID, "error", err)
					continue
				}
			}
		}
		allRegistered := true
		for _, ok := range registered {
			allRegistered = allRegistered && ok
		}
		if allRegistered && !linksRegistered {
			batches := []telemetry.DeviceLinksBatch{
				{DeviceID: "router-01", Links: []telemetry.DeviceLink{{From: "router-01", To: "switch-01", Type: "depends_on"}}},
				{DeviceID: "switch-01", Links: []telemetry.DeviceLink{{From: "switch-01", To: "server-01", Type: "depends_on"}}},
			}
			linksRegistered = true
			for _, batch := range batches {
				body, err := json.Marshal(batch)
				if err == nil {
					err = client.Post(ctx, "/api/v1/device-links/register", body)
				}
				if err != nil {
					linksRegistered = false
					logger.Warn("simulator topology registration failed", "device", batch.DeviceID, "error", err)
				}
			}
		}
		for i, device := range devices {
			if !registered[i] {
				continue
			}
			if !lastMetricAt[i].IsZero() && time.Since(lastMetricAt[i]) < metricInterval {
				continue
			}
			deviceScenario := scenarioForDevice(device.DeviceID, scenarioName)
			metric, logs := generator.Sample(deviceScenario, device.DeviceID, time.Now())
			body, err := json.Marshal(telemetry.MetricsBatch{Device: device, Metrics: []telemetry.Metrics{metric}, Scenario: deviceScenario})
			if err == nil {
				err = client.Post(ctx, "/api/v1/ingest/metrics", body)
			}
			if err != nil {
				logger.Warn("simulator metrics delivery failed", "device", device.DeviceID, "error", err)
			}
			if len(logs) > 0 {
				logsBody, e := json.Marshal(telemetry.LogsBatch{Device: device, Logs: logs})
				if e == nil {
					e = client.Post(ctx, "/api/v1/ingest/logs", logsBody)
				}
				if e != nil && !errors.Is(e, context.Canceled) {
					logger.Warn("simulator log delivery failed", "device", device.DeviceID, "error", e)
				}
			}
			lastMetricAt[i] = time.Now()
		}
	}
	send()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func bulkDevices() []telemetry.Device {
	names := []string{"Airtel Edge Router", "Metro Aggregation Switch", "Regional Compute Server", "Campus Core Router", "Backhaul Switch", "Telemetry Worker", "Transit Router", "Service Edge Switch", "Batch Processing Server", "Access Router", "Distribution Switch", "Storage Server", "Backup Router", "Campus Access Switch", "Reporting Server", "Transit Edge Router", "Lab Aggregation Switch", "Simulation Worker", "Failover Router"}
	statuses := []string{"up", "degraded", "up", "up", "degraded", "up", "up", "degraded", "up", "up", "degraded", "up", "up", "up", "degraded", "up", "up", "down", "up"}
	types := []string{"router", "switch", "server"}
	devices := make([]telemetry.Device, 0, len(names))
	for index, name := range names {
		n := index + 1
		id := fmt.Sprintf("bulk-sim-%02d", n)
		devices = append(devices, telemetry.Device{
			DeviceID: id, Name: name, DeviceType: types[index%len(types)], SourceType: "simulated", Hostname: id,
			Tags: []string{"simulated", "bulk-demo", "internet-topology-zoo"},
			Location: &telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{72.8777 + float64(index%7)*0.018, 19.0760 + float64(index/7)*0.018}},
			Status: statuses[index], DemoSeed: telemetry.BulkDatasetMarker, Schema: 1,
		})
	}
	return devices
}

func scenarioForDevice(deviceID, configured string) string {
	if configured != "" && configured != "normal" {
		return configured
	}
	switch deviceID {
	case "demo-router-01":
		return "cpu_spike"
	case "demo-switch-01":
		return "latency_spike"
	case "demo-server-01":
		return "availability_drop"
	case "demo-router-02":
		return "packet_loss_storm"
	case "demo-switch-02":
		return "memory_spike"
	case "demo-server-02":
		return "normal"
	case "bulk-sim-02":
		return "cpu_spike"
	case "bulk-sim-05":
		return "latency_spike"
	case "bulk-sim-08":
		return "packet_loss_storm"
	case "bulk-sim-11":
		return "memory_spike"
	case "bulk-sim-15":
		return "disk_spike"
	case "bulk-sim-18":
		return "availability_drop"
	default:
		return configured
	}
}
