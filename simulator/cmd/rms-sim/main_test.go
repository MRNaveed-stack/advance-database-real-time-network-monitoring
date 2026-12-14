package main

import "testing"

func TestExplicitScenarioOverridesDefaultDeviceScenarios(t *testing.T) {
	for _, deviceID := range []string{"demo-router-01", "demo-switch-01", "demo-server-01", "bulk-sim-02", "router-01"} {
		if got := scenarioForDevice(deviceID, "cascade_failure"); got != "cascade_failure" {
			t.Errorf("scenarioForDevice(%q, cascade_failure) = %q", deviceID, got)
		}
	}
}

func TestNormalScenarioKeepsBuiltInDemoMeasurements(t *testing.T) {
	if got := scenarioForDevice("demo-router-01", "normal"); got != "cpu_spike" {
		t.Errorf("normal demo scenario for demo-router-01 = %q, want cpu_spike", got)
	}
	if got := scenarioForDevice("bulk-sim-02", "normal"); got != "cpu_spike" {
		t.Errorf("normal demo scenario for bulk-sim-02 = %q, want cpu_spike", got)
	}
}
