package config

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr          string
	MongoURI            string
	MongoDatabase       string
	JWTSecret           []byte
	AllowedOrigin       string
	BodyLimit           int64
	PollingInterval     time.Duration
	Thresholds          map[string]float64
	ConsecutiveBreaches int
	DeviceTokens        map[string]string
	SimulatedDeviceIDs  []string
}

func Load() (Config, error) {
	c := Config{ListenAddr: env("RMS_LISTEN_ADDR", ":8080"), MongoURI: os.Getenv("RMS_MONGODB_URI"), MongoDatabase: env("RMS_MONGODB_DATABASE", "rms"), JWTSecret: []byte(os.Getenv("RMS_JWT_SECRET")), AllowedOrigin: os.Getenv("RMS_ALLOWED_ORIGIN"), BodyLimit: 1 << 20, PollingInterval: 15 * time.Second, ConsecutiveBreaches: 3, Thresholds: map[string]float64{"cpuUsage": 85, "memoryUsage": 90, "diskUsage": 90, "latencyMs": 250, "packetLossPct": 5, "availability": 99}, DeviceTokens: map[string]string{}, SimulatedDeviceIDs: []string{"router-01", "switch-01", "server-01"}}
	if c.MongoURI == "" || len(c.JWTSecret) < 32 {
		return Config{}, errors.New("RMS_MONGODB_URI and a JWT secret of at least 32 bytes are required")
	}
	if raw := os.Getenv("RMS_DEVICE_TOKENS_JSON"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &c.DeviceTokens); err != nil {
			return Config{}, errors.New("RMS_DEVICE_TOKENS_JSON must be a JSON object keyed by device ID")
		}
	}
	if raw := os.Getenv("RMS_SIMULATED_DEVICE_IDS"); raw != "" {
		c.SimulatedDeviceIDs = []string{}
		for _, id := range strings.Split(raw, ",") {
			if id = strings.TrimSpace(id); id != "" {
				c.SimulatedDeviceIDs = append(c.SimulatedDeviceIDs, id)
			}
		}
	}
	for _, id := range []string{"kali-01", "linux-01", "linux-02", "sim-01", "windows-01"} {
		if len(c.DeviceTokens[id]) < 32 {
			return Config{}, errors.New("RMS_DEVICE_TOKENS_JSON must include all five device tokens with at least 32 characters")
		}
	}
	if v := os.Getenv("RMS_BODY_LIMIT_BYTES"); v != "" {
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 1024 {
			return Config{}, errors.New("RMS_BODY_LIMIT_BYTES must be at least 1024")
		}
		c.BodyLimit = n
	}
	if v := os.Getenv("RMS_POLLING_INTERVAL"); v != "" {
		d, e := time.ParseDuration(v)
		if e != nil || d < time.Second {
			return Config{}, errors.New("RMS_POLLING_INTERVAL must be at least 1s")
		}
		c.PollingInterval = d
	}
	if v := os.Getenv("RMS_CONSECUTIVE_BREACHES"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 20 {
			return Config{}, errors.New("RMS_CONSECUTIVE_BREACHES must be between 1 and 20")
		}
		c.ConsecutiveBreaches = n
	}
	for key, name := range map[string]string{"cpuUsage": "RMS_THRESHOLD_CPU", "memoryUsage": "RMS_THRESHOLD_MEMORY", "diskUsage": "RMS_THRESHOLD_DISK", "latencyMs": "RMS_THRESHOLD_LATENCY_MS", "packetLossPct": "RMS_THRESHOLD_PACKET_LOSS_PCT", "availability": "RMS_THRESHOLD_AVAILABILITY"} {
		if v := os.Getenv(name); v != "" {
			n, e := strconv.ParseFloat(v, 64)
			if e != nil || n < 0 {
				return Config{}, errors.New(name + " must be non-negative")
			}
			c.Thresholds[key] = n
		}
	}
	if c.AllowedOrigin != "" && !strings.HasPrefix(c.AllowedOrigin, "https://") {
		return Config{}, errors.New("RMS_ALLOWED_ORIGIN must use HTTPS")
	}
	return c, nil
}
func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
