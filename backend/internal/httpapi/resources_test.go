package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rms/backend/internal/auth"
	"rms/backend/internal/models"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

func (f *fakeStore) GetDevice(_ context.Context, id string) (telemetry.Device, error) {
	if device, ok := f.demoDevices[id]; ok {
		return device, nil
	}
	if f.device.DeviceID == "" || id != f.device.DeviceID {
		return telemetry.Device{}, store.ErrNotFound
	}
	return f.device, nil
}
func (f *fakeStore) DeviceMetrics(_ context.Context, _ string, _, _ time.Time, resolution string) ([]models.MetricPoint, error) {
	f.metricResolution = resolution
	return f.metrics, nil
}
func (f *fakeStore) CreateDevice(_ context.Context, device telemetry.Device) error {
	f.device = device
	return nil
}
func (f *fakeStore) UpdateDevice(_ context.Context, id string, update models.DeviceUpdate) (telemetry.Device, error) {
	if f.device.DeviceID != id {
		return telemetry.Device{}, store.ErrNotFound
	}
	if update.Name != nil {
		f.device.Name = *update.Name
	}
	if update.Location != nil {
		f.device.Location = update.Location
	}
	return f.device, nil
}
func (f *fakeStore) FindDevicesNear(_ context.Context, longitude, latitude, distance float64) ([]telemetry.Device, error) {
	f.geoMode, f.near = "near", [3]float64{longitude, latitude, distance}
	return []telemetry.Device{f.device}, nil
}
func (f *fakeStore) FindDevicesWithin(_ context.Context, west, south, east, north float64) ([]telemetry.Device, error) {
	f.geoMode, f.within = "within", [4]float64{west, south, east, north}
	return []telemetry.Device{f.device}, nil
}
func (f *fakeStore) SearchDeviceLogs(_ context.Context, _, query string, _, _ *time.Time, skip, limit int) (models.LogPage, error) {
	f.logQuery = query
	return models.LogPage{Items: []models.LogEntry{}, Total: 0, Skip: skip, Limit: limit}, nil
}
func (f *fakeStore) DeviceLinks(context.Context) ([]models.DeviceLink, error) {
	return f.links, nil
}
func (f *fakeStore) DeviceLink(_ context.Context, id string) (models.DeviceLink, error) {
	for _, item := range f.links {
		if item.LinkID == id {
			return item, nil
		}
	}
	return models.DeviceLink{}, store.ErrNotFound
}
func (f *fakeStore) CreateDeviceLink(_ context.Context, item models.DeviceLink) (models.DeviceLink, error) {
	item.LinkID, item.CreatedAt, item.SchemaVersion = "link-created", time.Now().UTC(), 1
	f.links = append(f.links, item)
	return item, nil
}
func (f *fakeStore) UpdateDeviceLink(_ context.Context, id string, update models.DeviceLinkUpdate) (models.DeviceLink, error) {
	for index := range f.links {
		if f.links[index].LinkID == id {
			if update.To != nil {
				f.links[index].To = *update.To
			}
			if update.Type != nil {
				f.links[index].Type = *update.Type
			}
			return f.links[index], nil
		}
	}
	return models.DeviceLink{}, store.ErrNotFound
}
func (f *fakeStore) DeleteDeviceLink(_ context.Context, id string) error {
	for index := range f.links {
		if f.links[index].LinkID == id {
			f.links = append(f.links[:index], f.links[index+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}
func (f *fakeStore) BlastRadius(context.Context, string) (models.BlastRadius, error) {
	return f.blast, nil
}
func (f *fakeStore) DeviceInterfaces(context.Context, string) ([]models.DeviceInterface, error) {
	return nil, nil
}
func (f *fakeStore) DeviceEvents(context.Context, string, int, int) ([]telemetry.Event, int64, error) {
	return nil, 0, nil
}
func (f *fakeStore) DeviceIncidents(context.Context, string, int, int) ([]models.Incident, int64, error) {
	return nil, 0, nil
}
func (f *fakeStore) GetSettings(context.Context) (models.Settings, error) {
	if !f.settingsExists {
		return models.Settings{}, store.ErrNotFound
	}
	return f.settings, nil
}
func (f *fakeStore) CreateSettings(_ context.Context, settings models.Settings) error {
	f.settings, f.settingsExists = settings, true
	return nil
}
func (f *fakeStore) UpdateSettings(_ context.Context, settings models.Settings) (models.Settings, error) {
	if !f.settingsExists {
		return models.Settings{}, store.ErrNotFound
	}
	f.settings = settings
	return settings, nil
}
func (f *fakeStore) DeleteSettings(context.Context) error { f.settingsExists = false; return nil }
func (f *fakeStore) ListUsers(context.Context, int, int) ([]models.User, int64, error) {
	return f.users, int64(len(f.users)), nil
}
func (f *fakeStore) GetUser(_ context.Context, id string) (models.User, error) {
	for _, item := range f.users {
		if item.UserID == id {
			return item, nil
		}
	}
	return models.User{}, store.ErrNotFound
}
func (f *fakeStore) CreateUser(_ context.Context, user models.User) error {
	f.createdUser = user
	f.users = append(f.users, user)
	return nil
}
func (f *fakeStore) UpdateUser(_ context.Context, id string, update models.UserUpdate) (models.User, error) {
	for index := range f.users {
		if f.users[index].UserID == id {
			if update.Role != nil {
				f.users[index].Role = *update.Role
			}
			if update.Active != nil {
				f.users[index].Active = update.Active
			}
			if update.Name != nil {
				f.users[index].Name = *update.Name
			}
			return f.users[index], nil
		}
	}
	return models.User{}, store.ErrNotFound
}
func (f *fakeStore) DeleteUser(_ context.Context, id string) error {
	for index := range f.users {
		if f.users[index].UserID == id {
			f.users = append(f.users[:index], f.users[index+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}
func (f *fakeStore) QueryPerformance(context.Context) ([]models.QueryPlanComparison, error) {
	return f.queryPlans, nil
}

func authorizedRequest(t *testing.T, role, method, path, body string) *http.Request {
	t.Helper()
	service := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	token, err := service.Issue("admin-1", "admin@example.test", role, false)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}

func TestDeviceMetricsSelectRawAndRollupResolution(t *testing.T) {
	f := &fakeStore{device: telemetry.Device{DeviceID: "device-1"}}
	server := testServer(f, false)
	window := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		duration time.Duration
		want     string
	}{{time.Hour, "raw"}, {7 * 24 * time.Hour, "1h"}, {60 * 24 * time.Hour, "1d"}} {
		from, to := window.Add(-test.duration).Format(time.RFC3339), window.Format(time.RFC3339)
		request := authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/device-1/metrics?from="+from+"&to="+to, "")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if response.Code != http.StatusOK || f.metricResolution != test.want {
			t.Fatalf("resolution %s: status=%d used=%s body=%s", test.want, response.Code, f.metricResolution, response.Body.String())
		}
	}
	request := authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/device-1/metrics?from=bad&to=bad", "")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid range status=%d", response.Code)
	}
}

func TestGeospatialHandlersParseNearAndWithin(t *testing.T) {
	f := &fakeStore{device: telemetry.Device{DeviceID: "geo-1"}}
	server := testServer(f, false)
	for _, test := range []struct{ path, mode string }{{"/api/v1/devices/geo?near=72.8,19.0&maxDistanceMeters=5000", "near"}, {"/api/v1/devices/geo?bbox=67,6,98,37", "within"}} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, test.path, ""))
		if response.Code != http.StatusOK || f.geoMode != test.mode {
			t.Fatalf("%s: status=%d mode=%q body=%s", test.mode, response.Code, f.geoMode, response.Body.String())
		}
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/geo?near=72.8,19.0&maxDistanceMeters=nope", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid distance status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/geo?bbox=NaN,6,98,37", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("non-finite bbox status=%d", response.Code)
	}
}

func TestDeviceCRUDPersistsAndReturnsGeoJSONPoint(t *testing.T) {
	f := &fakeStore{}
	server := testServer(f, false)
	invalid := `{"deviceId":"device-bad","name":"Router","deviceType":"router","sourceType":"simulated","schemaVersion":1,"location":{"type":"Point","coordinates":[72.8777,19.076,10]}}`
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPost, "/api/v1/devices", invalid))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid GeoJSON coordinates accepted: %d %s", response.Code, response.Body.String())
	}
	invalid = `{"deviceId":"device-null","name":"Router","deviceType":"router","sourceType":"simulated","schemaVersion":1,"location":{"type":"Point","coordinates":[null,19.076]}}`
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPost, "/api/v1/devices", invalid))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("non-numeric GeoJSON coordinate accepted: %d", response.Code)
	}
	create := `{"deviceId":"device-1","name":"Router","deviceType":"router","sourceType":"simulated","schemaVersion":1,"location":{"type":"Point","coordinates":[72.8777,19.076]}}`
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPost, "/api/v1/devices", create))
	if response.Code != http.StatusCreated || f.device.Location == nil || f.device.Location.Coordinates[0] != 72.8777 {
		t.Fatalf("create location failed: %d %s", response.Code, response.Body.String())
	}
	update := `{"location":{"type":"Point","coordinates":[72.88,19.08]}}`
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodPatch, "/api/v1/devices/device-1", update))
	if response.Code != http.StatusOK || f.device.Location.Coordinates[0] != 72.88 || !strings.Contains(response.Body.String(), `"type":"Point"`) {
		t.Fatalf("update location failed: %d %s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodPatch, "/api/v1/devices/device-1", update))
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer updated location: %d", response.Code)
	}
}

func TestLogsUseStoreTextSearchAndOnlyReturnRealResults(t *testing.T) {
	f := &fakeStore{device: telemetry.Device{DeviceID: "device-1"}}
	server := testServer(f, false)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/device-1/logs?q=link+timeout", ""))
	if response.Code != http.StatusOK || f.logQuery != "link timeout" || !strings.Contains(response.Body.String(), `"items":[]`) {
		t.Fatalf("search result mismatch: status=%d query=%q body=%s", response.Code, f.logQuery, response.Body.String())
	}
}

func TestDeviceLinksCRUDAndBlastRadiusRoleChecks(t *testing.T) {
	f := &fakeStore{links: []models.DeviceLink{{LinkID: "link-1", From: "router-01", To: "switch-01", Type: "depends_on"}}, blast: models.BlastRadius{DeviceID: "router-01", AffectedDeviceIDs: []string{"switch-01"}}}
	server := testServer(f, false)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodPost, "/api/v1/device-links", `{"from":"router-01","to":"server-01","type":"depends_on"}`))
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer create status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodPost, "/api/v1/device-links", `{"from":"router-01","to":"server-01","type":"depends_on"}`))
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), "link-created") {
		t.Fatalf("operator create status=%d body=%s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodPatch, "/api/v1/device-links/link-1", `{"to":"server-01"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("update status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/devices/router-01/blast-radius", ""))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "switch-01") {
		t.Fatalf("blast radius status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSettingsAndUserAdministrationAreAdminOnly(t *testing.T) {
	f := &fakeStore{settingsExists: true, settings: models.DefaultSettings()}
	server := testServer(f, false)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodGet, "/api/v1/settings", ""))
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator settings status=%d", response.Code)
	}
	settingsBody := `{"thresholds":{"cpuUsage":85,"memoryUsage":90,"diskUsage":90,"latencyMs":250,"packetLossPct":5,"availability":99},"pollingIntervalSeconds":20,"consecutiveBreaches":3,"retentionPolicy":{"metricsDays":30,"logsDays":14}}`
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPut, "/api/v1/settings", settingsBody))
	if response.Code != http.StatusOK || f.settings.PollingIntervalSeconds != 20 {
		t.Fatalf("settings update status=%d body=%s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/users", ""))
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer users status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPost, "/api/v1/users", `{"name":"New User","email":"new@example.test","password":"a-long-password-123","role":"viewer"}`))
	if response.Code != http.StatusCreated || strings.Contains(response.Body.String(), "passwordHash") || strings.Contains(response.Body.String(), "a-long-password-123") || !strings.HasPrefix(f.createdUser.PasswordHash, "$2") {
		t.Fatalf("user create did not protect credentials: status=%d body=%s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal([]byte(response.Body.String()), new(map[string]any)); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsAndUserCRUDRoutes(t *testing.T) {
	f := &fakeStore{users: []models.User{{UserID: "user-2", Name: "Operator", Email: "op@example.test", Role: "operator"}}}
	server := testServer(f, false)
	settingsBody := `{"thresholds":{"cpuUsage":85,"memoryUsage":90,"diskUsage":90,"latencyMs":250,"packetLossPct":5,"availability":99},"pollingIntervalSeconds":15,"consecutiveBreaches":3,"retentionPolicy":{"metricsDays":30,"logsDays":14}}`
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPost, "/api/v1/settings", settingsBody))
	if response.Code != http.StatusCreated {
		t.Fatalf("settings create status=%d %s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodDelete, "/api/v1/settings", ""))
	if response.Code != http.StatusNoContent || f.settingsExists {
		t.Fatalf("settings delete status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodGet, "/api/v1/users/user-2", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("user read status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodPatch, "/api/v1/users/user-2", `{"role":"viewer"}`))
	if response.Code != http.StatusOK || f.users[0].Role != "viewer" {
		t.Fatalf("user update status=%d body=%s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodDelete, "/api/v1/users/user-2", ""))
	if response.Code != http.StatusNoContent || len(f.users) != 0 {
		t.Fatalf("user delete status=%d", response.Code)
	}
}

func TestDeviceLinkReadAndDeleteRoutes(t *testing.T) {
	f := &fakeStore{links: []models.DeviceLink{{LinkID: "link-1", From: "router-01", To: "switch-01", Type: "depends_on"}}}
	server := testServer(f, false)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "viewer", http.MethodGet, "/api/v1/device-links/link-1", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("link read status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodDelete, "/api/v1/device-links/link-1", ""))
	if response.Code != http.StatusNoContent || len(f.links) != 0 {
		t.Fatalf("link delete status=%d", response.Code)
	}
}

func TestQueryPerformanceIsAdminOnlyAndReturnsStats(t *testing.T) {
	f := &fakeStore{queryPlans: []models.QueryPlanComparison{{Name: "logs", WithIndex: models.QueryPlanStats{TotalKeysExamined: 2, TotalDocsExamined: 1, NReturned: 1, ExecutionTimeMillis: 1}}}}
	server := testServer(f, false)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "operator", http.MethodGet, "/api/v1/admin/query-performance", ""))
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator query stats status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, authorizedRequest(t, "admin", http.MethodGet, "/api/v1/admin/query-performance", ""))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "totalDocsExamined") {
		t.Fatalf("query stats status=%d body=%s", response.Code, response.Body.String())
	}
}
