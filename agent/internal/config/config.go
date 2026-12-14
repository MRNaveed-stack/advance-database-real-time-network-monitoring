package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

type Config struct {
	DeviceID       string
	Name           string
	DeviceType     string
	SourceType     string
	APIBaseURL     string
	Token          string
	Interval       time.Duration
	LogPaths       []string
	InterfaceCIDRs []string
	SpoolPath      string
	ProbeTarget    string
}

func Load() (Config, error) {
	c := Config{DeviceID: os.Getenv("RMS_DEVICE_ID"), Name: os.Getenv("RMS_DEVICE_NAME"), DeviceType: os.Getenv("RMS_DEVICE_TYPE"), SourceType: "vm", APIBaseURL: strings.TrimRight(os.Getenv("RMS_API_URL"), "/"), Token: os.Getenv("RMS_INGEST_TOKEN"), Interval: 15 * time.Second, SpoolPath: "/var/lib/rms-agent/spool.jsonl"}
	if v := os.Getenv("RMS_POLL_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return Config{}, errors.New("RMS_POLL_INTERVAL must be a duration of at least 1s")
		}
		c.Interval = d
	}
	if v, set := os.LookupEnv("RMS_LOG_PATHS"); set {
		if strings.TrimSpace(v) == "" {
			c.LogPaths = nil
		} else {
			c.LogPaths = strings.Split(v, string(os.PathListSeparator))
		}
	}
	if v := os.Getenv("RMS_INTERFACE_CIDRS"); v != "" {
		for _, cidr := range strings.Split(v, ",") {
			if cidr = strings.TrimSpace(cidr); cidr != "" {
				if _, _, err := net.ParseCIDR(cidr); err != nil {
					return Config{}, errors.New("RMS_INTERFACE_CIDRS must contain valid comma-separated CIDRs")
				}
				c.InterfaceCIDRs = append(c.InterfaceCIDRs, cidr)
			}
		}
	}
	if runtime.GOOS == "windows" {
		// Windows collection is limited to metrics and explicitly selected interfaces.
		// Do not read Windows event logs or user log files, even if paths are configured.
		c.LogPaths = nil
	}
	if v := os.Getenv("RMS_SPOOL_PATH"); v != "" {
		c.SpoolPath = v
	}
	if c.DeviceID == "" || c.Name == "" || c.APIBaseURL == "" || c.Token == "" {
		return Config{}, errors.New("RMS_DEVICE_ID, RMS_DEVICE_NAME, RMS_API_URL, and RMS_INGEST_TOKEN are required")
	}
	if target := os.Getenv("RMS_PROBE_TARGET"); target != "" {
		c.ProbeTarget = target
	} else {
		u, err := url.Parse(c.APIBaseURL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return Config{}, errors.New("RMS_API_URL must be an absolute HTTP(S) URL")
		}
		port := u.Port()
		if port == "" {
			if u.Scheme == "https" {
				port = "443"
			} else {
				port = "80"
			}
		}
		c.ProbeTarget = net.JoinHostPort(u.Hostname(), port)
	}
	return c, nil
}
