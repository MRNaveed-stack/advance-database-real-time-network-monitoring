package store

import (
	"context"
	"errors"
	"rms/backend/internal/models"
	"rms/shared/telemetry"
	"time"
)

var ErrNotFound = errors.New("record not found")
var ErrUnauthorized = errors.New("invalid device token")
var ErrConflict = errors.New("record already exists")
var ErrLastAdministrator = errors.New("cannot remove the last administrator")

type Store interface {
	Ping(context.Context) error
	Ready(context.Context) error
	Register(context.Context, string, telemetry.Device) error
	SaveMetrics(context.Context, string, telemetry.MetricsBatch, []telemetry.Event) error
	SaveLogs(context.Context, string, telemetry.LogsBatch) error
	ListDevices(context.Context, int, int) ([]telemetry.Device, int64, error)
	ListIncidents(context.Context, int, int) ([]models.Incident, int64, error)
	Dashboard(context.Context) (models.Dashboard, error)
	Incident(context.Context, string) (models.Incident, error)
	UpdateIncident(context.Context, string, models.IncidentUpdate, string) (models.Incident, error)
	Authenticate(context.Context, string) (models.User, error)
	ChangePassword(context.Context, string, string) error
	GetDevice(context.Context, string) (telemetry.Device, error)
	CreateDevice(context.Context, telemetry.Device) error
	UpdateDevice(context.Context, string, models.DeviceUpdate) (telemetry.Device, error)
	FindDevicesNear(context.Context, float64, float64, float64) ([]telemetry.Device, error)
	FindDevicesWithin(context.Context, float64, float64, float64, float64) ([]telemetry.Device, error)
	DeviceMetrics(context.Context, string, time.Time, time.Time, string) ([]models.MetricPoint, error)
	DeviceInterfaces(context.Context, string) ([]models.DeviceInterface, error)
	SearchDeviceLogs(context.Context, string, string, *time.Time, *time.Time, int, int) (models.LogPage, error)
	DeviceEvents(context.Context, string, int, int) ([]telemetry.Event, int64, error)
	DeviceIncidents(context.Context, string, int, int) ([]models.Incident, int64, error)
	DeviceLinks(context.Context) ([]models.DeviceLink, error)
	DeviceLink(context.Context, string) (models.DeviceLink, error)
	CreateDeviceLink(context.Context, models.DeviceLink) (models.DeviceLink, error)
	UpdateDeviceLink(context.Context, string, models.DeviceLinkUpdate) (models.DeviceLink, error)
	DeleteDeviceLink(context.Context, string) error
	RegisterDeviceLinks(context.Context, string, []telemetry.DeviceLink) error
	BlastRadius(context.Context, string) (models.BlastRadius, error)
	GetSettings(context.Context) (models.Settings, error)
	CreateSettings(context.Context, models.Settings) error
	UpdateSettings(context.Context, models.Settings) (models.Settings, error)
	DeleteSettings(context.Context) error
	ListUsers(context.Context, int, int) ([]models.User, int64, error)
	GetUser(context.Context, string) (models.User, error)
	CreateUser(context.Context, models.User) error
	UpdateUser(context.Context, string, models.UserUpdate) (models.User, error)
	DeleteUser(context.Context, string) error
	QueryPerformance(context.Context) ([]models.QueryPlanComparison, error)
	MarkSilent(context.Context, int, ...string) (int64, error)
	Close(context.Context) error
}
