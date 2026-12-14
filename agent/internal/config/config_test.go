package config

import (
	"os"
	"runtime"
	"testing"
)

func TestWindowsConfigDisablesLogCollectionAndParsesInterfaceAllowlist(t *testing.T) {
	t.Setenv("RMS_DEVICE_ID", "windows-01")
	t.Setenv("RMS_DEVICE_NAME", "Windows Host")
	t.Setenv("RMS_DEVICE_TYPE", "server")
	t.Setenv("RMS_API_URL", "http://192.168.56.1:8080")
	t.Setenv("RMS_INGEST_TOKEN", "test-token")
	t.Setenv("RMS_POLL_INTERVAL", "1s")
	t.Setenv("RMS_LOG_PATHS", `C:\Users\sample\personal.log`)
	t.Setenv("RMS_INTERFACE_CIDRS", "192.168.56.1/32")

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && len(got.LogPaths) != 0 {
		t.Fatalf("Windows agent must not collect log files, got %v", got.LogPaths)
	}
	if len(got.InterfaceCIDRs) != 1 || got.InterfaceCIDRs[0] != "192.168.56.1/32" {
		t.Fatalf("host-only interface allowlist was not parsed: %v", got.InterfaceCIDRs)
	}
}

func TestEmptyLogPathSettingDisablesLogCollection(t *testing.T) {
	t.Setenv("RMS_DEVICE_ID", "test-device")
	t.Setenv("RMS_DEVICE_NAME", "Test Device")
	t.Setenv("RMS_API_URL", "http://127.0.0.1:8080")
	t.Setenv("RMS_INGEST_TOKEN", "local-test-token-not-a-secret")
	t.Setenv("RMS_LOG_PATHS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.LogPaths) != 0 {
		t.Fatalf("empty RMS_LOG_PATHS must disable log collection, got %v paths", len(cfg.LogPaths))
	}
}

func TestLogCollectionIsOffByDefault(t *testing.T) {
	t.Setenv("RMS_DEVICE_ID", "test-device")
	t.Setenv("RMS_DEVICE_NAME", "Test Device")
	t.Setenv("RMS_API_URL", "http://127.0.0.1:8080")
	t.Setenv("RMS_INGEST_TOKEN", "local-test-token-not-a-secret")
	prior, hadPrior := os.LookupEnv("RMS_LOG_PATHS")
	if err := os.Unsetenv("RMS_LOG_PATHS"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if hadPrior {
			_ = os.Setenv("RMS_LOG_PATHS", prior)
		} else {
			_ = os.Unsetenv("RMS_LOG_PATHS")
		}
	})

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.LogPaths) != 0 {
		t.Fatalf("log collection must be opt-in, got %v paths", cfg.LogPaths)
	}
}

func TestInvalidInterfaceAllowlistIsRejected(t *testing.T) {
	t.Setenv("RMS_DEVICE_ID", "windows-01")
	t.Setenv("RMS_DEVICE_NAME", "Windows Host")
	t.Setenv("RMS_DEVICE_TYPE", "server")
	t.Setenv("RMS_API_URL", "http://192.168.56.1:8080")
	t.Setenv("RMS_INGEST_TOKEN", "test-token")
	t.Setenv("RMS_INTERFACE_CIDRS", "not-a-cidr")

	if _, err := Load(); err == nil {
		t.Fatal("expected invalid interface CIDR to be rejected")
	}
}
