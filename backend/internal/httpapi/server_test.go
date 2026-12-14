package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"rms/backend/internal/auth"
	"rms/backend/internal/detect"
	"rms/backend/internal/models"
	"rms/backend/internal/sse"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

type fakeStore struct {
	store.Store
	readyErr         error
	savedMetrics     int
	savedLogs        int
	registered       int
	user             models.User
	changedPassword  bool
	device           telemetry.Device
	metrics          []models.MetricPoint
	metricResolution string
	geoMode          string
	near             [3]float64
	within           [4]float64
	logQuery         string
	links            []models.DeviceLink
	blast            models.BlastRadius
	settings         models.Settings
	settingsExists   bool
	users            []models.User
	createdUser      models.User
	queryPlans       []models.QueryPlanComparison
	demoDevices      map[string]telemetry.Device
	savedEvents      int
	savedDeviceIDs   []string
}

func (f *fakeStore) Ready(context.Context) error { return f.readyErr }
func (f *fakeStore) Register(_ context.Context, _ string, device telemetry.Device) error {
	f.registered++
	f.device = device
	return nil
}
func (f *fakeStore) SaveMetrics(_ context.Context, _ string, b telemetry.MetricsBatch, events []telemetry.Event) error {
	f.savedMetrics += len(b.Metrics)
	f.savedEvents += len(events)
	f.savedDeviceIDs = append(f.savedDeviceIDs, b.Device.DeviceID)
	return nil
}
func (f *fakeStore) SaveLogs(_ context.Context, _ string, b telemetry.LogsBatch) error {
	f.savedLogs += len(b.Logs)
	return nil
}
func (f *fakeStore) Authenticate(context.Context, string) (models.User, error) { return f.user, nil }
func (f *fakeStore) ChangePassword(_ context.Context, _ string, hash string) error {
	f.changedPassword = true
	f.user.PasswordHash = hash
	f.user.MustChangePassword = false
	return nil
}

func testServer(f *fakeStore, httpServer bool) http.Handler {
	svc := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	return New(f, detect.New(map[string]float64{"cpuUsage": 80}, 1), svc, slog.New(slog.NewTextHandler(io.Discard, nil)), sse.NewHub(), map[string]string{"linux-01": strings.Repeat("t", 40), "windows-01": strings.Repeat("w", 40), "sim-01": strings.Repeat("s", 40)}, []string{"router-01", "switch-01", "server-01"}, "", 1024*1024)
}
func TestHealthReadyAndUnavailable(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Code != 200 {
		t.Fatalf("health=%d", w.Code)
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 200 {
		t.Fatalf("ready=%d", w.Code)
	}
	f.readyErr = context.DeadlineExceeded
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 {
		t.Fatalf("unready=%d", w.Code)
	}
}
func TestMetricsIngestValidatesAndPassesDeviceToken(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	v := 42.0
	payload := telemetry.MetricsBatch{Device: telemetry.Device{DeviceID: "linux-01", Name: "Linux", DeviceType: "vm", SourceType: "vm", Schema: 1}, Metrics: []telemetry.Metrics{{Timestamp: time.Now().UTC(), CPUUsage: &v, Schema: 1}}}
	body, _ := json.Marshal(payload)
	r := httptest.NewRequest("POST", "/api/v1/ingest/metrics", strings.NewReader(string(body)))
	r.Header.Set("X-Device-Token", strings.Repeat("t", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 || f.savedMetrics != 1 {
		t.Fatalf("status=%d saved=%d body=%s", w.Code, f.savedMetrics, w.Body.String())
	}
}
func TestInvalidMetricDoesNotReachStore(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	v := 101.0
	payload := telemetry.MetricsBatch{Device: telemetry.Device{DeviceID: "linux-01", Name: "Linux", DeviceType: "vm", SourceType: "vm", Schema: 1}, Metrics: []telemetry.Metrics{{Timestamp: time.Now(), CPUUsage: &v, Schema: 1}}}
	body, _ := json.Marshal(payload)
	r := httptest.NewRequest("POST", "/api/v1/ingest/metrics", strings.NewReader(string(body)))
	r.Header.Set("X-Device-Token", strings.Repeat("t", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 400 || f.savedMetrics != 0 {
		t.Fatalf("status=%d saved=%d", w.Code, f.savedMetrics)
	}
}

func TestDeviceTokenCannotRegisterAnotherDevice(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	body := `{"deviceId":"linux-02","name":"Linux","deviceType":"vm","sourceType":"vm","schemaVersion":1}`
	r := httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(body))
	r.Header.Set("X-Device-Token", strings.Repeat("t", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 || f.registered != 0 {
		t.Fatalf("cross-device token accepted: status=%d registered=%d", w.Code, f.registered)
	}
}

func TestWindowsAgentRegistersWithItsOwnVMToken(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	body := `{"deviceId":"windows-01","name":"Windows Host","deviceType":"server","sourceType":"vm","schemaVersion":1}`
	r := httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(body))
	r.Header.Set("X-Device-Token", strings.Repeat("w", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 204 || f.registered != 1 || f.device.DeviceID != "windows-01" {
		t.Fatalf("windows agent registration rejected: status=%d registered=%d", w.Code, f.registered)
	}

	r = httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(body))
	r.Header.Set("X-Device-Token", strings.Repeat("t", 40))
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 || f.registered != 1 {
		t.Fatalf("Linux token accepted for windows-01: status=%d registered=%d", w.Code, f.registered)
	}
}

func TestSimulatorTokenOnlyRegistersConfiguredSyntheticDevices(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	valid := `{"deviceId":"router-01","name":"Router","deviceType":"router","sourceType":"simulated","schemaVersion":1}`
	r := httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(valid))
	r.Header.Set("X-Device-Token", strings.Repeat("s", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 204 || f.registered != 1 {
		t.Fatalf("valid synthetic device rejected: status=%d", w.Code)
	}
	invalid := `{"deviceId":"router-99","name":"Router","deviceType":"router","sourceType":"simulated","schemaVersion":1}`
	r = httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(invalid))
	r.Header.Set("X-Device-Token", strings.Repeat("s", 40))
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 || f.registered != 1 {
		t.Fatalf("unconfigured synthetic device accepted: status=%d", w.Code)
	}
}

func TestSimulatorTokenRegistersAndMarksFixedDemoDevice(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	body := `{"deviceId":"demo-router-01","name":"Demo Router","deviceType":"router","sourceType":"simulated","status":"degraded","schemaVersion":1}`
	r := httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(body))
	r.Header.Set("X-Device-Token", strings.Repeat("s", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 204 || f.registered != 1 || f.device.DemoSeed != telemetry.DemoSeedMarker || f.device.Status != "degraded" {
		t.Fatalf("fixed demo device not accepted/marked: status=%d device=%+v", w.Code, f.device)
	}
}
func TestLoginReturnsBearerButNotPasswordHash(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse-battery"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeStore{user: models.User{UserID: "u1", Name: "Operator", Email: "op@example.test", Role: "operator", PasswordHash: string(hash)}}
	s := testServer(f, false)
	body := `{"email":"OP@example.test","password":"correct-horse-battery"}`
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(body)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "accessToken") || strings.Contains(w.Body.String(), string(hash)) {
		t.Fatalf("unexpected login response: %d %s", w.Code, w.Body.String())
	}
}
func TestLoginRejectsBadPassword(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.MinCost)
	f := &fakeStore{user: models.User{PasswordHash: string(hash)}}
	s := testServer(f, false)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"a","password":"wrong"}`)))
	if w.Code != 401 {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestForcedPasswordChangeBlocksOtherRoutes(t *testing.T) {
	svc := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	token, err := svc.Issue("u1", "op@example.test", "operator", true)
	if err != nil {
		t.Fatal(err)
	}
	s := New(&fakeStore{}, detect.New(nil, 1), svc, slog.New(slog.NewTextHandler(io.Discard, nil)), sse.NewHub(), nil, []string{}, "", 1<<20)
	r := httptest.NewRequest("GET", "/api/v1/dashboard/summary", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("forced password user got dashboard: %d", w.Code)
	}
}

func TestChangePasswordUpdatesHashAndReturnsNormalToken(t *testing.T) {
	oldHash, _ := bcrypt.GenerateFromPassword([]byte("old-password-long"), bcrypt.MinCost)
	f := &fakeStore{user: models.User{UserID: "u1", Email: "op@example.test", Role: "operator", PasswordHash: string(oldHash), MustChangePassword: true}}
	svc := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	s := New(f, detect.New(nil, 1), svc, slog.New(slog.NewTextHandler(io.Discard, nil)), sse.NewHub(), map[string]string{}, []string{}, "", 1<<20)
	oldToken, _ := svc.Issue(f.user.UserID, f.user.Email, f.user.Role, true)
	r := httptest.NewRequest("POST", "/api/v1/auth/change-password", strings.NewReader(`{"currentPassword":"old-password-long","newPassword":"new-password-strong"}`))
	r.Header.Set("Authorization", "Bearer "+oldToken)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !f.changedPassword {
		t.Fatalf("password change failed: %d %s", w.Code, w.Body.String())
	}
	if bcrypt.CompareHashAndPassword([]byte(f.user.PasswordHash), []byte("new-password-strong")) != nil {
		t.Fatal("new password hash not stored")
	}
	var response struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	claims, err := svc.Parse(response.AccessToken)
	if err != nil || claims.MustChangePassword {
		t.Fatalf("replacement token still requires password change: %+v %v", claims, err)
	}
}
func TestUnknownJSONFieldRejected(t *testing.T) {
	f := &fakeStore{}
	s := testServer(f, false)
	r := httptest.NewRequest("POST", "/api/v1/devices/register", strings.NewReader(`{"deviceId":"d","name":"n","sourceType":"vm","schemaVersion":1,"secret":"x"}`))
	r.Header.Set("X-Device-Token", strings.Repeat("x", 40))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 400 || f.registered != 0 {
		t.Fatalf("status=%d registered=%d", w.Code, f.registered)
	}
}

func TestCascadeFailureDemoOnlyTargetsMarkedSimulatedDevices(t *testing.T) {
	f := &fakeStore{demoDevices: map[string]telemetry.Device{}}
	for _, id := range cascadeDemoDeviceIDs {
		f.demoDevices[id] = telemetry.Device{DeviceID: id, Name: id, DeviceType: "server", SourceType: "simulated", DemoSeed: "rms-demo-v1", Schema: 1}
	}
	service := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	adminToken, err := service.Issue("demo-admin", "demo-admin@rms.local", "admin", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := New(f, detect.New(map[string]float64{"cpuUsage": 80, "memoryUsage": 90, "diskUsage": 90, "latencyMs": 250, "packetLossPct": 5, "availability": 99}, 1), service, slog.New(slog.NewTextHandler(io.Discard, nil)), sse.NewHub(), map[string]string{"sim-01": strings.Repeat("s", 40)}, []string{"router-01", "switch-01", "server-01"}, "", 1<<20)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/cascade-failure", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted || f.savedMetrics != 3 || f.savedEvents == 0 {
		t.Fatalf("cascade demo failed: status=%d metrics=%d events=%d body=%s", w.Code, f.savedMetrics, f.savedEvents, w.Body.String())
	}
	for _, id := range f.savedDeviceIDs {
		if !strings.HasPrefix(id, "demo-") || id == "linux-01" {
			t.Fatalf("cascade demo wrote to an unexpected device: %s", id)
		}
	}
}

func TestCascadeFailureDemoRejectsUnmarkedTargets(t *testing.T) {
	f := &fakeStore{demoDevices: map[string]telemetry.Device{}}
	for _, id := range cascadeDemoDeviceIDs {
		f.demoDevices[id] = telemetry.Device{DeviceID: id, Name: id, DeviceType: "server", SourceType: "simulated", Schema: 1}
	}
	service := auth.New([]byte("01234567890123456789012345678901"), time.Minute)
	adminToken, _ := service.Issue("demo-admin", "demo-admin@rms.local", "admin", false)
	handler := New(f, detect.New(map[string]float64{"cpuUsage": 80}, 1), service, slog.New(slog.NewTextHandler(io.Discard, nil)), sse.NewHub(), map[string]string{"sim-01": strings.Repeat("s", 40)}, []string{}, "", 1<<20)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/cascade-failure", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusConflict || f.savedMetrics != 0 {
		t.Fatalf("unmarked devices were accepted: status=%d metrics=%d", w.Code, f.savedMetrics)
	}
}
