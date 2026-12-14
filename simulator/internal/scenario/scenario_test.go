package scenario

import (
	"testing"
	"time"
)

func TestScenariosProduceBoundedMeasurements(t *testing.T) {
	for _, name := range []string{"normal", "cpu_spike", "memory_spike", "disk_spike", "latency_spike", "packet_loss_storm", "availability_drop", "device_down", "cascade_failure"} {
		if !Valid(name) {
			t.Fatalf("scenario %q invalid", name)
		}
		m, _ := Sample(name, "router-01", time.Now())
		if err := m.Validate(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	spike, _ := Sample("cpu_spike", "router-01", time.Now())
	if *spike.CPUUsage < 90 {
		t.Fatalf("spike CPU=%v", *spike.CPUUsage)
	}
	_, logs := Sample("cascade_failure", "router-01", time.Now())
	if len(logs) != 1 || logs[0].Severity != "critical" {
		t.Fatalf("cascade log missing: %#v", logs)
	}
}

func TestAlertScenariosBreachTheirConfiguredMetric(t *testing.T) {
	cases := []struct {
		name      string
		metric    string
		threshold float64
		below     bool
	}{
		{name: "cpu_spike", metric: "cpuUsage", threshold: 85},
		{name: "memory_spike", metric: "memoryUsage", threshold: 90},
		{name: "disk_spike", metric: "diskUsage", threshold: 90},
		{name: "latency_spike", metric: "latencyMs", threshold: 250},
		{name: "packet_loss_storm", metric: "packetLossPct", threshold: 5},
		{name: "availability_drop", metric: "availability", threshold: 99, below: true},
		{name: "device_down", metric: "availability", threshold: 99, below: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metrics, _ := Sample(tc.name, "router-01", time.Now())
			value := metrics.Values()[tc.metric]
			if value == nil {
				t.Fatalf("scenario omitted %s", tc.metric)
			}
			if tc.below && *value >= tc.threshold || !tc.below && *value <= tc.threshold {
				t.Fatalf("%s=%v does not breach threshold %v", tc.metric, *value, tc.threshold)
			}
		})
	}
}

func TestCascadeFailureBreachesEveryThreshold(t *testing.T) {
	metrics, _ := Sample("cascade_failure", "router-01", time.Now())
	thresholds := map[string]float64{"cpuUsage": 85, "memoryUsage": 90, "diskUsage": 90, "latencyMs": 250, "packetLossPct": 5}
	for name, threshold := range thresholds {
		if value := metrics.Values()[name]; value == nil || *value <= threshold {
			t.Fatalf("cascade %s=%v does not breach threshold %v", name, value, threshold)
		}
	}
	if value := metrics.Values()["availability"]; value == nil || *value >= 99 {
		t.Fatalf("cascade availability=%v does not breach the low threshold", value)
	}
}
