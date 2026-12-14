package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"rms/agent/internal/collect"
	"rms/agent/internal/config"
	"rms/agent/internal/logs"
	"rms/agent/internal/ship"
	sharedship "rms/shared/ship"
	"rms/shared/telemetry"
)

type queued struct {
	Path string          `json:"path"`
	Body json.RawMessage `json:"body"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration invalid", "error", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sender := sharedship.Client{BaseURL: cfg.APIBaseURL, Token: cfg.Token, Attempts: 3, Backoff: 250 * time.Millisecond}
	spool := &ship.Spool{Path: cfg.SpoolPath}
	tailer := logs.NewTailer()
	collector := collect.SystemCollector{SampleInterval: time.Second, ProbeTarget: cfg.ProbeTarget, ProbeTimeout: 2 * time.Second, InterfaceCIDRs: cfg.InterfaceCIDRs}
	device := telemetry.Device{DeviceID: cfg.DeviceID, Name: cfg.Name, DeviceType: cfg.DeviceType, SourceType: cfg.SourceType, Hostname: cfg.Name, Schema: 1}
	registered := false
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	run := func() {
		if !registered {
			registrationDevice := device
			registrationDevice.Interfaces = collect.Interfaces(cfg.DeviceID, cfg.InterfaceCIDRs...)
			registration, _ := json.Marshal(registrationDevice)
			if err := sender.Post(ctx, "/api/v1/devices/register", registration); err == nil {
				registered = true
			} else {
				logger.Warn("device registration failed", "error", err)
				return
			}
		}
		_, _ = spool.Drain(func(raw []byte) error {
			var item queued
			if err := json.Unmarshal(raw, &item); err != nil {
				return err
			}
			if len(cfg.LogPaths) == 0 && item.Path == "/api/v1/ingest/logs" {
				return ship.ErrDefer
			}
			return sender.Post(ctx, item.Path, item.Body)
		})
		metric, err := collector.Snapshot(ctx, cfg.DeviceID)
		if err != nil {
			logger.Warn("metric collection failed", "error", err)
			return
		}
		batch := telemetry.MetricsBatch{Device: device, Metrics: []telemetry.Metrics{metric}}
		postOrQueue(ctx, sender, spool, "/api/v1/ingest/metrics", batch, logger)
		all := make([]telemetry.LogRecord, 0, 100)
		for _, path := range cfg.LogPaths {
			source := "syslog"
			if strings.Contains(path, "auth") {
				source = "auth"
			}
			records, e := tailer.ReadNew(path, source, 100-len(all))
			if e != nil && !errors.Is(e, os.ErrNotExist) {
				logger.Warn("log read failed", "path", path, "error", e)
			}
			all = append(all, records...)
			if len(all) >= 100 {
				break
			}
		}
		if len(all) > 0 {
			postOrQueue(ctx, sender, spool, "/api/v1/ingest/logs", telemetry.LogsBatch{Device: device, Logs: all}, logger)
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func postOrQueue(ctx context.Context, sender sharedship.Client, spool *ship.Spool, path string, payload any, logger *slog.Logger) {
	body, err := json.Marshal(payload)
	if err != nil {
		logger.Error("payload encoding failed", "error", err)
		return
	}
	if err = sender.Post(ctx, path, body); err == nil {
		return
	}
	queuedBody, _ := json.Marshal(queued{Path: path, Body: body})
	if spoolErr := spool.Enqueue(queuedBody); spoolErr != nil {
		logger.Error("telemetry delivery failed and spool rejected payload", "error", spoolErr)
	} else {
		logger.Warn("telemetry queued for retry", "endpoint", path)
	}
}
