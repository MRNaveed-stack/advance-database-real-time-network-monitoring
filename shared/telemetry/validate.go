package telemetry

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var ErrInvalidPayload = errors.New("invalid telemetry payload")

func (d Device) Validate() error {
	if strings.TrimSpace(d.DeviceID) == "" || strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("%w: deviceId and name are required", ErrInvalidPayload)
	}
	if d.SourceType != "simulated" && d.SourceType != "vm" {
		return fmt.Errorf("%w: sourceType must be simulated or vm", ErrInvalidPayload)
	}
	if d.DeviceType != "" && d.DeviceType != "router" && d.DeviceType != "switch" && d.DeviceType != "server" && d.DeviceType != "vm" {
		return fmt.Errorf("%w: unsupported deviceType", ErrInvalidPayload)
	}
	if d.Schema != 1 {
		return fmt.Errorf("%w: schemaVersion must be 1", ErrInvalidPayload)
	}
	if d.Location != nil {
		if d.Location.Type != "Point" || d.Location.Coordinates[0] < -180 || d.Location.Coordinates[0] > 180 || d.Location.Coordinates[1] < -90 || d.Location.Coordinates[1] > 90 {
			return fmt.Errorf("%w: location must be a GeoJSON Point with valid longitude/latitude coordinates", ErrInvalidPayload)
		}
	}
	if len(d.Links) > 100 {
		return fmt.Errorf("%w: at most 100 device links are allowed per registration", ErrInvalidPayload)
	}
	if len(d.Interfaces) > 100 {
		return fmt.Errorf("%w: at most 100 interfaces are allowed per registration", ErrInvalidPayload)
	}
	for _, item := range d.Interfaces {
		if strings.TrimSpace(item.Name) == "" || (item.State != "up" && item.State != "down" && item.State != "unknown") || item.Schema != 1 || item.UpdatedAt.IsZero() {
			return fmt.Errorf("%w: each interface needs a name, a valid state, timestamp, and schemaVersion 1", ErrInvalidPayload)
		}
	}
	return nil
}

func (m Metrics) Validate() error {
	if m.Timestamp.IsZero() || m.Timestamp.After(time.Now().Add(5*time.Minute)) {
		return fmt.Errorf("%w: timestamp is missing or in the future", ErrInvalidPayload)
	}
	if m.Schema != 1 {
		return fmt.Errorf("%w: schemaVersion must be 1", ErrInvalidPayload)
	}
	count := 0
	for name, value := range m.Values() {
		if value == nil {
			continue
		}
		count++
		if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
			return fmt.Errorf("%w: %s must be a finite non-negative number", ErrInvalidPayload, name)
		}
		if (name == "cpuUsage" || name == "memoryUsage" || name == "diskUsage" || name == "packetLossPct" || name == "availability") && *value > 100 {
			return fmt.Errorf("%w: %s must be at most 100", ErrInvalidPayload, name)
		}
	}
	if count == 0 {
		return fmt.Errorf("%w: at least one measured metric is required", ErrInvalidPayload)
	}
	for name, value := range map[string]*float64{"bandwidthIn": m.BandwidthIn, "bandwidthOut": m.BandwidthOut} {
		if value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0) {
			return fmt.Errorf("%w: %s must be a finite non-negative number", ErrInvalidPayload, name)
		}
	}
	return nil
}

func (l LogRecord) Validate() error {
	if l.Timestamp.IsZero() || l.Message == "" || len(l.Message) > 16*1024 || l.Schema != 1 {
		return fmt.Errorf("%w: log requires timestamp, message (<=16 KiB), and schemaVersion 1", ErrInvalidPayload)
	}
	if l.Source != "syslog" && l.Source != "auth" && l.Source != "journald" && l.Source != "app" {
		return fmt.Errorf("%w: unsupported log source", ErrInvalidPayload)
	}
	if l.Severity != "debug" && l.Severity != "info" && l.Severity != "notice" && l.Severity != "warning" && l.Severity != "error" && l.Severity != "critical" && l.Severity != "alert" && l.Severity != "emergency" {
		return fmt.Errorf("%w: unsupported log severity", ErrInvalidPayload)
	}
	return nil
}
