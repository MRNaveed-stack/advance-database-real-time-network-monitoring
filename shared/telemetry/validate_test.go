package telemetry

import (
	"errors"
	"testing"
	"time"
)

func TestMetricsRequireMeasuredFiniteValues(t *testing.T) {
	if err := (Metrics{Timestamp: time.Now(), Schema: 1}).Validate(); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("empty metric must fail: %v", err)
	}
	bad := 101.0
	if err := (Metrics{Timestamp: time.Now(), CPUUsage: &bad, Schema: 1}).Validate(); err == nil {
		t.Fatal("out-of-range CPU must fail")
	}
	ok := 73.5
	if err := (Metrics{Timestamp: time.Now(), CPUUsage: &ok, Schema: 1}).Validate(); err != nil {
		t.Fatalf("valid CPU rejected: %v", err)
	}
}

func TestDeviceRequiresAllowedSourceAndVersion(t *testing.T) {
	d := Device{DeviceID: "d", Name: "demo", SourceType: "vm", Schema: 1}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	d.SourceType = "unknown"
	if err := d.Validate(); err == nil {
		t.Fatal("unknown source should fail")
	}
}
