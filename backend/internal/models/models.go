package models

import (
	"rms/shared/telemetry"
	"time"
)

type User struct {
	UserID             string     `json:"userId" bson:"userId"`
	Name               string     `json:"name" bson:"name"`
	Email              string     `json:"email" bson:"email"`
	Role               string     `json:"role" bson:"role"`
	PasswordHash       string     `json:"-" bson:"passwordHash"`
	MustChangePassword bool       `json:"mustChangePassword" bson:"forcePasswordChange"`
	Active             *bool      `json:"active,omitempty" bson:"active,omitempty"`
	CreatedAt          time.Time  `json:"createdAt,omitempty" bson:"createdAt,omitempty"`
	LastLoginAt        *time.Time `json:"lastLoginAt,omitempty" bson:"lastLoginAt,omitempty"`
}
type Incident struct {
	IncidentID        string         `json:"incidentId" bson:"incidentId"`
	Title             string         `json:"title" bson:"title"`
	Description       string         `json:"description" bson:"description"`
	Severity          string         `json:"severity" bson:"severity"`
	Status            string         `json:"status" bson:"status"`
	EventIDs          []string       `json:"eventIds" bson:"eventIds"`
	AffectedDeviceIDs []string       `json:"affectedDeviceIds" bson:"affectedDeviceIds"`
	FirstSeenAt       time.Time      `json:"firstSeenAt" bson:"firstSeenAt"`
	LastSeenAt        time.Time      `json:"lastSeenAt" bson:"lastSeenAt"`
	ResolvedAt        *time.Time     `json:"resolvedAt,omitempty" bson:"resolvedAt,omitempty"`
	CorrelationKey    string         `json:"correlationKey" bson:"correlationKey"`
	Timeline          []TimelineItem `json:"timeline" bson:"timeline"`
	SchemaVersion     int            `json:"schemaVersion" bson:"schemaVersion"`
	DemoSeed          string         `json:"demoSeed,omitempty" bson:"demoSeed,omitempty"`
}
type TimelineItem struct {
	Status string    `json:"status" bson:"status"`
	At     time.Time `json:"at" bson:"at"`
	Note   string    `json:"note,omitempty" bson:"note,omitempty"`
	By     string    `json:"by,omitempty" bson:"by,omitempty"`
}
type Dashboard struct {
	DevicesByStatus     map[string]int64  `json:"devicesByStatus"`
	IncidentsBySeverity map[string]int64  `json:"incidentsBySeverity"`
	RecentEvents        []telemetry.Event `json:"recentEvents"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}
type IncidentUpdate struct {
	Status   string  `json:"status,omitempty"`
	Assignee *string `json:"assignee,omitempty"`
	Note     string  `json:"note,omitempty"`
}
