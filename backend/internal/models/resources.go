package models

import (
	"errors"
	"fmt"
	"math"
	"time"

	"rms/shared/telemetry"
)

type DeviceUpdate struct {
	Name          *string                 `json:"name,omitempty"`
	Hostname      *string                 `json:"hostname,omitempty"`
	Tags          *[]string               `json:"tags,omitempty"`
	Location      *telemetry.GeoJSONPoint `json:"location,omitempty"`
	LocationLabel *string                 `json:"locationLabel,omitempty"`
}

type DeviceLink struct {
	LinkID           string    `json:"linkId" bson:"linkId"`
	From             string    `json:"from" bson:"from"`
	To               string    `json:"to" bson:"to"`
	Type             string    `json:"type" bson:"type"`
	IsSimulated      bool      `json:"isSimulated,omitempty" bson:"isSimulated,omitempty"`
	SimulationSource string    `json:"simulationSource,omitempty" bson:"simulationSource,omitempty"`
	CreatedAt        time.Time `json:"createdAt" bson:"createdAt"`
	Depth            int       `json:"depth,omitempty" bson:"depth,omitempty"`
	SchemaVersion    int       `json:"schemaVersion" bson:"schemaVersion"`
}

type DeviceLinkUpdate struct {
	To   *string `json:"to,omitempty"`
	Type *string `json:"type,omitempty"`
}

type BlastRadius struct {
	DeviceID          string       `json:"deviceId"`
	AffectedDeviceIDs []string     `json:"affectedDeviceIds"`
	Links             []DeviceLink `json:"links"`
}

type MetricPoint struct {
	DeviceID      string    `json:"deviceId"`
	Timestamp     time.Time `json:"timestamp"`
	CPUUsage      *float64  `json:"cpuUsage,omitempty"`
	MemoryUsage   *float64  `json:"memoryUsage,omitempty"`
	DiskUsage     *float64  `json:"diskUsage,omitempty"`
	BandwidthIn   *float64  `json:"bandwidthIn,omitempty"`
	BandwidthOut  *float64  `json:"bandwidthOut,omitempty"`
	LatencyMS     *float64  `json:"latencyMs,omitempty"`
	PacketLoss    *float64  `json:"packetLossPct,omitempty"`
	Availability  *float64  `json:"availability,omitempty"`
	SampleCount   int64     `json:"sampleCount,omitempty"`
	SchemaVersion int       `json:"schemaVersion"`
}

type MetricSeries struct {
	DeviceID   string        `json:"deviceId"`
	Resolution string        `json:"resolution"`
	Items      []MetricPoint `json:"items"`
}

type DeviceInterface struct {
	InterfaceID   string    `json:"interfaceId" bson:"interfaceId"`
	DeviceID      string    `json:"deviceId" bson:"deviceId"`
	DeviceName    string    `json:"deviceName,omitempty" bson:"deviceName,omitempty"`
	Name          string    `json:"name" bson:"name"`
	MACAddress    string    `json:"macAddress,omitempty" bson:"macAddress,omitempty"`
	IPAddress     string    `json:"ipAddress,omitempty" bson:"ipAddress,omitempty"`
	State         string    `json:"state" bson:"state"`
	Speed         float64   `json:"speed,omitempty" bson:"speed,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt" bson:"updatedAt"`
	SchemaVersion int       `json:"schemaVersion" bson:"schemaVersion"`
}

type LogEntry struct {
	Timestamp time.Time      `json:"timestamp" bson:"timestamp"`
	DeviceID  string         `json:"deviceId" bson:"deviceId"`
	Source    string         `json:"source" bson:"source"`
	Severity  string         `json:"severity" bson:"severity"`
	Message   string         `json:"message" bson:"message"`
	Fields    map[string]any `json:"fields,omitempty" bson:"fields,omitempty"`
}

type Settings struct {
	SettingKey             string             `json:"settingKey" bson:"settingKey"`
	Thresholds             map[string]float64 `json:"thresholds" bson:"thresholds"`
	PollingIntervalSeconds int                `json:"pollingIntervalSeconds" bson:"pollingIntervalSeconds"`
	ConsecutiveBreaches    int                `json:"consecutiveBreaches" bson:"consecutiveBreaches"`
	RetentionPolicy        RetentionPolicy    `json:"retentionPolicy" bson:"retentionPolicy"`
	UpdatedAt              time.Time          `json:"updatedAt" bson:"updatedAt"`
	UpdatedBy              string             `json:"updatedBy" bson:"updatedBy"`
	SchemaVersion          int                `json:"schemaVersion" bson:"schemaVersion"`
}

type SettingsInput struct {
	Thresholds             map[string]float64 `json:"thresholds"`
	PollingIntervalSeconds int                `json:"pollingIntervalSeconds"`
	ConsecutiveBreaches    int                `json:"consecutiveBreaches"`
	RetentionPolicy        RetentionPolicy    `json:"retentionPolicy"`
}

func DefaultSettings() Settings {
	return Settings{
		SettingKey:             globalSettingsKeyName,
		Thresholds:             map[string]float64{"cpuUsage": 85, "memoryUsage": 90, "diskUsage": 90, "latencyMs": 250, "packetLossPct": 5, "availability": 99},
		PollingIntervalSeconds: 15,
		ConsecutiveBreaches:    3,
		RetentionPolicy:        RetentionPolicy{MetricsDays: 30, LogsDays: 14},
		SchemaVersion:          1,
	}
}

const globalSettingsKeyName = "global"

type RetentionPolicy struct {
	MetricsDays int `json:"metricsDays" bson:"metricsDays"`
	LogsDays    int `json:"logsDays" bson:"logsDays"`
}

func (s Settings) Validate() error {
	if s.PollingIntervalSeconds < 1 || s.PollingIntervalSeconds > 3600 {
		return errors.New("pollingIntervalSeconds must be between 1 and 3600")
	}
	if s.ConsecutiveBreaches < 1 || s.ConsecutiveBreaches > 20 {
		return errors.New("consecutiveBreaches must be between 1 and 20")
	}
	if s.RetentionPolicy.MetricsDays < 1 || s.RetentionPolicy.MetricsDays > 365 || s.RetentionPolicy.LogsDays < 1 || s.RetentionPolicy.LogsDays > 365 {
		return errors.New("retention days must be between 1 and 365")
	}
	if len(s.Thresholds) == 0 {
		return errors.New("at least one threshold is required")
	}
	allowed := map[string]bool{"cpuUsage": true, "memoryUsage": true, "diskUsage": true, "latencyMs": true, "packetLossPct": true, "availability": true}
	for name := range allowed {
		if _, exists := s.Thresholds[name]; !exists {
			return fmt.Errorf("missing threshold %q", name)
		}
	}
	for name, value := range s.Thresholds {
		if !allowed[name] || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1e9 {
			return fmt.Errorf("invalid threshold %q", name)
		}
		if (name == "cpuUsage" || name == "memoryUsage" || name == "diskUsage" || name == "packetLossPct" || name == "availability") && value > 100 {
			return fmt.Errorf("%s threshold must be at most 100", name)
		}
	}
	return nil
}

type UserCreate struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type UserUpdate struct {
	Name               *string `json:"name,omitempty"`
	Email              *string `json:"email,omitempty"`
	Password           *string `json:"password,omitempty"`
	Role               *string `json:"role,omitempty"`
	Active             *bool   `json:"active,omitempty"`
	MustChangePassword *bool   `json:"mustChangePassword,omitempty"`
}

type LogPage struct {
	Items []LogEntry `json:"items"`
	Total int64      `json:"total"`
	Skip  int        `json:"skip"`
	Limit int        `json:"limit"`
}

type QueryPlanStats struct {
	TotalKeysExamined   int64 `json:"totalKeysExamined" bson:"totalKeysExamined"`
	TotalDocsExamined   int64 `json:"totalDocsExamined" bson:"totalDocsExamined"`
	NReturned           int64 `json:"nReturned" bson:"nReturned"`
	ExecutionTimeMillis int64 `json:"executionTimeMillis" bson:"executionTimeMillis"`
}

type QueryPlanComparison struct {
	Name        string         `json:"name" bson:"name"`
	Collection  string         `json:"collection" bson:"collection"`
	IndexName   string         `json:"indexName" bson:"indexName"`
	WithIndex   QueryPlanStats `json:"withIndex" bson:"withIndex"`
	NaturalScan QueryPlanStats `json:"naturalScan" bson:"naturalScan"`
}
