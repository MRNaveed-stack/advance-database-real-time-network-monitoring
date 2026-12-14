package telemetry

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const DemoSeedMarker = "rms-demo-v1"
const BulkDatasetMarker = "rms-bulk-v1"

// IsDemoDeviceID identifies the six fixed simulated fixtures used by the local RMS demo.
func IsDemoDeviceID(id string) bool {
	switch id {
	case "demo-router-01", "demo-switch-01", "demo-server-01", "demo-router-02", "demo-switch-02", "demo-server-02":
		return true
	default:
		return false
	}
}

func IsBulkSimDeviceID(id string) bool {
	return strings.HasPrefix(id, "bulk-sim-")
}

type Device struct {
	DeviceID      string             `json:"deviceId" bson:"deviceId"`
	Name          string             `json:"name" bson:"name"`
	DeviceType    string             `json:"deviceType" bson:"deviceType"`
	SourceType    string             `json:"sourceType" bson:"sourceType"`
	Hostname      string             `json:"hostname,omitempty" bson:"hostname,omitempty"`
	Tags          []string           `json:"tags,omitempty" bson:"tags,omitempty"`
	Location      *GeoJSONPoint      `json:"location,omitempty" bson:"location,omitempty"`
	LocationLabel string             `json:"locationLabel,omitempty" bson:"locationLabel,omitempty"`
	Links         []DeviceLink       `json:"links,omitempty" bson:"-"`
	CreatedAt     time.Time          `json:"createdAt,omitempty" bson:"createdAt,omitempty"`
	LastSeenAt    *time.Time         `json:"lastSeenAt,omitempty" bson:"lastSeenAt,omitempty"`
	Status        string             `json:"status,omitempty" bson:"status,omitempty"`
	Schema        int                `json:"schemaVersion" bson:"schemaVersion"`
	DemoSeed      string             `json:"demoSeed,omitempty" bson:"demoSeed,omitempty"`
	Interfaces    []NetworkInterface `json:"interfaces,omitempty" bson:"-"`
}

// NetworkInterface contains only information measured from the local host.
type NetworkInterface struct {
	InterfaceID string    `json:"interfaceId" bson:"interfaceId"`
	Name        string    `json:"name" bson:"name"`
	MACAddress  string    `json:"macAddress,omitempty" bson:"macAddress,omitempty"`
	IPAddress   string    `json:"ipAddress,omitempty" bson:"ipAddress,omitempty"`
	State       string    `json:"state" bson:"state"`
	Speed       float64   `json:"speed,omitempty" bson:"speed,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updatedAt"`
	Schema      int       `json:"schemaVersion" bson:"schemaVersion"`
}

type GeoJSONPoint struct {
	Type        string     `json:"type" bson:"type"`
	Coordinates [2]float64 `json:"coordinates" bson:"coordinates"`
}

func (p *GeoJSONPoint) UnmarshalJSON(data []byte) error {
	var value struct {
		Type        string            `json:"type"`
		Coordinates []json.RawMessage `json:"coordinates"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if len(value.Coordinates) != 2 {
		return errors.New("GeoJSON Point coordinates must contain longitude and latitude")
	}
	var longitude, latitude float64
	if len(value.Coordinates[0]) == 0 || string(value.Coordinates[0]) == "null" || json.Unmarshal(value.Coordinates[0], &longitude) != nil ||
		len(value.Coordinates[1]) == 0 || string(value.Coordinates[1]) == "null" || json.Unmarshal(value.Coordinates[1], &latitude) != nil {
		return errors.New("GeoJSON Point coordinates must be numeric")
	}
	p.Type = value.Type
	p.Coordinates = [2]float64{longitude, latitude}
	return nil
}

type DeviceLink struct {
	From             string `json:"from" bson:"from"`
	To               string `json:"to" bson:"to"`
	Type             string `json:"type" bson:"type"`
	IsSimulated      bool   `json:"isSimulated,omitempty" bson:"isSimulated,omitempty"`
	SimulationSource string `json:"simulationSource,omitempty" bson:"simulationSource,omitempty"`
}

type DeviceLinksBatch struct {
	DeviceID string       `json:"deviceId"`
	Links    []DeviceLink `json:"links"`
}

type Metrics struct {
	DeviceID     string    `json:"deviceId" bson:"-"`
	Timestamp    time.Time `json:"timestamp" bson:"timestamp"`
	CPUUsage     *float64  `json:"cpuUsage,omitempty" bson:"cpuUsage,omitempty"`
	MemoryUsage  *float64  `json:"memoryUsage,omitempty" bson:"memoryUsage,omitempty"`
	DiskUsage    *float64  `json:"diskUsage,omitempty" bson:"diskUsage,omitempty"`
	BandwidthIn  *float64  `json:"bandwidthIn,omitempty" bson:"bandwidthIn,omitempty"`
	BandwidthOut *float64  `json:"bandwidthOut,omitempty" bson:"bandwidthOut,omitempty"`
	LatencyMS    *float64  `json:"latencyMs,omitempty" bson:"latencyMs,omitempty"`
	PacketLoss   *float64  `json:"packetLossPct,omitempty" bson:"packetLossPct,omitempty"`
	Availability *float64  `json:"availability,omitempty" bson:"availability,omitempty"`
	Schema       int       `json:"schemaVersion" bson:"schemaVersion"`
}

type MetricsBatch struct {
	Device   Device    `json:"device"`
	Metrics  []Metrics `json:"metrics"`
	Scenario string    `json:"scenario,omitempty"`
}

type LogRecord struct {
	Timestamp time.Time      `json:"timestamp" bson:"timestamp"`
	Source    string         `json:"source" bson:"source"`
	Severity  string         `json:"severity" bson:"severity"`
	Message   string         `json:"message" bson:"message"`
	Fields    map[string]any `json:"fields,omitempty" bson:"fields,omitempty"`
	Schema    int            `json:"schemaVersion" bson:"schemaVersion"`
}

type LogsBatch struct {
	Device Device      `json:"device"`
	Logs   []LogRecord `json:"logs"`
}

type Event struct {
	EventID    string    `json:"eventId" bson:"eventId"`
	DeviceID   string    `json:"deviceId" bson:"deviceId"`
	Timestamp  time.Time `json:"timestamp" bson:"timestamp"`
	EventType  string    `json:"eventType" bson:"eventType"`
	MetricName string    `json:"metricName,omitempty" bson:"metricName,omitempty"`
	Observed   float64   `json:"observedValue,omitempty" bson:"observedValue,omitempty"`
	Threshold  float64   `json:"threshold,omitempty" bson:"threshold,omitempty"`
	Message    string    `json:"message" bson:"message"`
	Source     string    `json:"source" bson:"source"`
	Severity   string    `json:"severity" bson:"severity"`
	IncidentID string    `json:"incidentId,omitempty" bson:"incidentId,omitempty"`
	Schema     int       `json:"schemaVersion" bson:"schemaVersion"`
	DemoSeed   string    `json:"demoSeed,omitempty" bson:"demoSeed,omitempty"`
}

func (m Metrics) Values() map[string]*float64 {
	return map[string]*float64{
		"cpuUsage": m.CPUUsage, "memoryUsage": m.MemoryUsage, "diskUsage": m.DiskUsage,
		"latencyMs": m.LatencyMS, "packetLossPct": m.PacketLoss, "availability": m.Availability,
	}
}
