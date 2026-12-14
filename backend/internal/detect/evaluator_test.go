package detect

import (
	"rms/shared/telemetry"
	"testing"
	"time"
)

func TestConsecutiveBreachesAvoidFlapping(t *testing.T) {
	e := New(map[string]float64{"cpuUsage": 80}, 2)
	v := 90.0
	m := telemetry.Metrics{Timestamp: time.Now(), CPUUsage: &v}
	if got := e.Evaluate("d", m); len(got) != 0 {
		t.Fatal("single breach should not emit")
	}
	if got := e.Evaluate("d", m); len(got) != 1 || got[0].MetricName != "cpuUsage" {
		t.Fatalf("second breach should emit one event: %#v", got)
	}
	if got := e.Evaluate("d", m); len(got) != 0 {
		t.Fatal("counter should reset after event")
	}
}

func TestHealthySampleResetsBreachCounter(t *testing.T) {
	e := New(map[string]float64{"cpuUsage": 80}, 2)
	high := 90.0
	low := 20.0
	e.Evaluate("d", telemetry.Metrics{Timestamp: time.Now(), CPUUsage: &high})
	e.Evaluate("d", telemetry.Metrics{Timestamp: time.Now(), CPUUsage: &low})
	if got := e.Evaluate("d", telemetry.Metrics{Timestamp: time.Now(), CPUUsage: &high}); len(got) != 0 {
		t.Fatal("healthy sample must reset consecutive count")
	}
}

func TestSilenceTimeoutHasGraceForFastPolling(t *testing.T) {
	if got := SilenceTimeout(time.Second); got != 15*time.Second {
		t.Fatalf("one-second polling should allow at least 15 seconds, got %s", got)
	}
	if got := SilenceTimeout(15 * time.Second); got != 45*time.Second {
		t.Fatalf("15-second polling should allow three missed polls, got %s", got)
	}
	if got := SilenceTimeout(0); got != 45*time.Second {
		t.Fatalf("missing polling setting should use the 15-second default, got %s", got)
	}
}

func TestDeviceSilentUsesStrictGraceBoundary(t *testing.T) {
	lastSeen := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	grace := 15 * time.Second
	if DeviceSilent(lastSeen, lastSeen.Add(grace), grace) {
		t.Fatal("device must not be silent at the exact grace boundary")
	}
	if !DeviceSilent(lastSeen, lastSeen.Add(grace+time.Nanosecond), grace) {
		t.Fatal("device should be silent after the grace boundary")
	}
	if DeviceSilent(time.Time{}, lastSeen.Add(time.Hour), grace) {
		t.Fatal("device with no recorded heartbeat must not be treated as a stale heartbeat")
	}
}
