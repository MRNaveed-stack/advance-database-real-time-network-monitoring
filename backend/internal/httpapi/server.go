package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
	"rms/backend/internal/auth"
	"rms/backend/internal/detect"
	"rms/backend/internal/models"
	"rms/backend/internal/sse"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

type contextKey string

const claimsKey contextKey = "rmsClaims"

type Server struct {
	db                      store.Store
	evaluator               *detect.Evaluator
	tokens                  *auth.Service
	logger                  *slog.Logger
	hub                     *sse.Hub
	origin                  string
	bodyLimit               int64
	loginLimit, ingestLimit *limiter
	deviceTokens            map[string]string
	simulatedDeviceIDs      map[string]struct{}
}

func New(db store.Store, evaluator *detect.Evaluator, tokens *auth.Service, logger *slog.Logger, hub *sse.Hub, deviceTokens map[string]string, simulatedDeviceIDs []string, origin string, bodyLimit int64) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if hub == nil {
		hub = sse.NewHub()
	}
	if bodyLimit <= 0 {
		bodyLimit = 1 << 20
	}
	simulated := make(map[string]struct{}, len(simulatedDeviceIDs)+6)
	for _, id := range simulatedDeviceIDs {
		simulated[id] = struct{}{}
	}
	for _, id := range []string{"demo-router-01", "demo-switch-01", "demo-server-01", "demo-router-02", "demo-switch-02", "demo-server-02"} {
		simulated[id] = struct{}{}
	}
	// Nine simulator devices at a one-second poll rate need at most 540 metric
	// requests per minute, plus registration and optional log requests.
	s := &Server{db: db, evaluator: evaluator, tokens: tokens, logger: logger, hub: hub, origin: origin, bodyLimit: bodyLimit, loginLimit: newLimiter(time.Minute, 10), ingestLimit: newLimiter(time.Minute, 1200), deviceTokens: deviceTokens, simulatedDeviceIDs: simulated}
	r := chi.NewRouter()
	r.Use(s.recoverer, s.securityHeaders, s.cors)
	r.Get("/healthz", s.health)
	r.Get("/readyz", s.ready)
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", s.login)
		r.Group(func(r chi.Router) {
			r.Use(s.deviceRateLimit)
			r.Post("/devices/register", s.register)
			r.Post("/device-links/register", s.registerDeviceLinks)
			r.Post("/ingest/metrics", s.ingestMetrics)
			r.Post("/ingest/logs", s.ingestLogs)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate)
			r.Get("/auth/me", s.me)
			r.Post("/auth/change-password", s.changePassword)
			r.Get("/devices", s.devices)
			r.Get("/devices/geo", s.geoDevices)
			r.Post("/devices", s.createDevice)
			r.Get("/devices/{deviceID}", s.device)
			r.Patch("/devices/{deviceID}", s.updateDevice)
			r.Get("/devices/{deviceID}/metrics", s.deviceMetrics)
			r.Get("/devices/{deviceID}/interfaces", s.deviceInterfaces)
			r.Get("/devices/{deviceID}/logs", s.deviceLogs)
			r.Get("/devices/{deviceID}/events", s.deviceEvents)
			r.Get("/devices/{deviceID}/incidents", s.deviceIncidents)
			r.Get("/devices/{deviceID}/blast-radius", s.blastRadius)
			r.Get("/device-links", s.deviceLinks)
			r.Post("/device-links", s.createDeviceLink)
			r.Get("/device-links/{linkID}", s.deviceLink)
			r.Patch("/device-links/{linkID}", s.updateDeviceLink)
			r.Delete("/device-links/{linkID}", s.deleteDeviceLink)
			r.Get("/settings", s.getSettings)
			r.Post("/settings", s.createSettings)
			r.Put("/settings", s.updateSettings)
			r.Delete("/settings", s.deleteSettings)
			r.Get("/users", s.users)
			r.Post("/users", s.createUser)
			r.Get("/users/{userID}", s.user)
			r.Patch("/users/{userID}", s.updateUser)
			r.Delete("/users/{userID}", s.deleteUser)
			r.Get("/admin/query-performance", s.queryPerformance)
			r.Post("/demo/cascade-failure", s.cascadeFailureDemo)
			r.Get("/incidents", s.incidents)
			r.Get("/incidents/{incidentID}", s.incident)
			r.Patch("/incidents/{incidentID}", s.updateIncident)
			r.Get("/dashboard/summary", s.dashboard)
			r.Get("/dashboard/stream", s.stream)
		})
	})
	return r
}

var cascadeDemoDeviceIDs = []string{"demo-router-01", "demo-switch-01", "demo-server-01"}

func (s *Server) cascadeFailureDemo(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(claimsKey).(auth.Claims)
	if claims.Role != "admin" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "administrator access required"})
		return
	}
	token := s.deviceTokens["sim-01"]
	if token == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "simulator ingestion credentials are unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	devices := make([]telemetry.Device, 0, len(cascadeDemoDeviceIDs))
	for _, id := range cascadeDemoDeviceIDs {
		device, err := s.db.GetDevice(ctx, id)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "seed the isolated cascade demo devices before running this scenario"})
			return
		}
		if device.SourceType != "simulated" || device.DemoSeed != "rms-demo-v1" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "cascade demo target is not marked as isolated simulated data"})
			return
		}
		devices = append(devices, device)
	}
	count := s.evaluator.Required()
	if count < 1 || count > 20 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "runtime breach count is outside the supported range"})
		return
	}
	now := time.Now().UTC()
	prepared := make([]telemetry.MetricsBatch, 0, len(devices))
	preparedEvents := make([][]telemetry.Event, 0, len(devices))
	totalEvents := 0
	for _, device := range devices {
		batch := telemetry.MetricsBatch{Device: device, Scenario: "cascade_failure"}
		events := make([]telemetry.Event, 0)
		for sample := 0; sample < count; sample++ {
			metric := telemetry.Metrics{
				DeviceID: device.DeviceID, Timestamp: now.Add(-time.Duration(count-sample-1) * time.Second),
				CPUUsage: floatPtr(100), MemoryUsage: floatPtr(100), DiskUsage: floatPtr(100),
				LatencyMS: floatPtr(10000), PacketLoss: floatPtr(100), Availability: floatPtr(0), Schema: 1,
			}
			batch.Metrics = append(batch.Metrics, metric)
			events = append(events, s.evaluator.Evaluate(device.DeviceID, metric)...)
		}
		prepared = append(prepared, batch)
		preparedEvents = append(preparedEvents, events)
		totalEvents += len(events)
	}
	if totalEvents == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "current thresholds did not produce a breach; review the configured thresholds"})
		return
	}
	for i, batch := range prepared {
		if err := s.db.SaveMetrics(ctx, token, batch, preparedEvents[i]); err != nil {
			s.internalError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scenario": "cascade_failure", "simulatedDeviceIds": cascadeDemoDeviceIDs, "metricsAccepted": len(devices) * count, "eventsCreated": totalEvents})
}

func floatPtr(value float64) *float64 { return &value }
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ready(ctx); err != nil {
		writeJSON(w, 503, map[string]string{"status": "not_ready"})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ready"})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.loginLimit.allow(r) {
		writeJSON(w, 429, map[string]string{"error": "rate limit exceeded"})
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !s.decode(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	u, err := s.db.Authenticate(ctx, strings.ToLower(strings.TrimSpace(in.Email)))
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		writeJSON(w, 401, map[string]string{"error": "invalid credentials"})
		return
	}
	token, err := s.tokens.Issue(u.UserID, u.Email, u.Role, u.MustChangePassword)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"accessToken": token, "tokenType": "Bearer", "expiresIn": 900, "user": map[string]any{"userId": u.UserID, "email": u.Email, "name": u.Name, "role": u.Role, "mustChangePassword": u.MustChangePassword}})
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Device-Token")
	if len(token) < 32 {
		writeJSON(w, 401, map[string]string{"error": "invalid device token"})
		return
	}
	var d telemetry.Device
	if !s.decode(w, r, &d) {
		return
	}
	if err := d.Validate(); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if !s.tokenMatches(d.DeviceID, d.SourceType, token) {
		writeJSON(w, 401, map[string]string{"error": "invalid device token"})
		return
	}
	markKnownDemo(&d)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.db.Register(ctx, token, d); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (s *Server) ingestMetrics(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Device-Token")
	if token == "" {
		writeJSON(w, 401, map[string]string{"error": "device token required"})
		return
	}
	var b telemetry.MetricsBatch
	if !s.decode(w, r, &b) {
		return
	}
	if err := b.Device.Validate(); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if !s.tokenMatches(b.Device.DeviceID, b.Device.SourceType, token) {
		writeJSON(w, 401, map[string]string{"error": "invalid device token"})
		return
	}
	markKnownDemo(&b.Device)
	if len(b.Metrics) == 0 || len(b.Metrics) > 500 {
		writeJSON(w, 400, map[string]string{"error": "metrics batch must contain 1 to 500 items"})
		return
	}
	events := make([]telemetry.Event, 0)
	for i := range b.Metrics {
		b.Metrics[i].DeviceID = b.Device.DeviceID
		if err := b.Metrics[i].Validate(); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		events = append(events, s.evaluator.Evaluate(b.Device.DeviceID, b.Metrics[i])...)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := s.db.SaveMetrics(ctx, token, b, events); err != nil {
		if errors.Is(err, store.ErrUnauthorized) {
			writeJSON(w, 401, map[string]string{"error": "invalid device token"})
			return
		}
		s.internalError(w, err)
		return
	}
	writeJSON(w, 202, map[string]any{"accepted": len(b.Metrics), "eventsCreated": len(events)})
}
func (s *Server) ingestLogs(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Device-Token")
	if token == "" {
		writeJSON(w, 401, map[string]string{"error": "device token required"})
		return
	}
	var b telemetry.LogsBatch
	if !s.decode(w, r, &b) {
		return
	}
	if err := b.Device.Validate(); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if !s.tokenMatches(b.Device.DeviceID, b.Device.SourceType, token) {
		writeJSON(w, 401, map[string]string{"error": "invalid device token"})
		return
	}
	markKnownDemo(&b.Device)
	if len(b.Logs) == 0 || len(b.Logs) > 500 {
		writeJSON(w, 400, map[string]string{"error": "log batch must contain 1 to 500 items"})
		return
	}
	for _, l := range b.Logs {
		if err := l.Validate(); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := s.db.SaveLogs(ctx, token, b); err != nil {
		if errors.Is(err, store.ErrUnauthorized) {
			writeJSON(w, 401, map[string]string{"error": "invalid device token"})
			return
		}
		s.internalError(w, err)
		return
	}
	writeJSON(w, 202, map[string]any{"accepted": len(b.Logs)})
}

func markKnownDemo(device *telemetry.Device) {
	if device.SourceType == "simulated" && telemetry.IsDemoDeviceID(device.DeviceID) {
		device.DemoSeed = telemetry.DemoSeedMarker
	}
}
func (s *Server) devices(w http.ResponseWriter, r *http.Request) {
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	items, total, err := s.db.ListDevices(ctx, skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "skip": skip, "limit": limit})
}
func (s *Server) incidents(w http.ResponseWriter, r *http.Request) {
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	items, total, err := s.db.ListIncidents(ctx, skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "skip": skip, "limit": limit})
}
func (s *Server) incident(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := s.db.Incident(ctx, chi.URLParam(r, "incidentID"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, 404, map[string]string{"error": "incident not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, item)
}
func (s *Server) updateIncident(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(claimsKey).(auth.Claims)
	if claims.Role != "admin" && claims.Role != "operator" {
		writeJSON(w, 403, map[string]string{"error": "insufficient role"})
		return
	}
	var u models.IncidentUpdate
	if !s.decode(w, r, &u) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	item, err := s.db.UpdateIncident(ctx, chi.URLParam(r, "incidentID"), u, claims.Email)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, 404, map[string]string{"error": "incident not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, item)
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	d, err := s.db.Dashboard(ctx)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, d)
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Context().Value(claimsKey).(auth.Claims)
	writeJSON(w, 200, map[string]string{"userId": c.UserID, "email": c.Email, "role": c.Role})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(claimsKey).(auth.Claims)
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !s.decode(w, r, &input) {
		return
	}
	if len(input.NewPassword) < 12 || len(input.NewPassword) > 72 {
		writeJSON(w, 400, map[string]string{"error": "new password must contain 12 to 72 bytes"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	user, err := s.db.Authenticate(ctx, claims.Email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.CurrentPassword)) != nil {
		writeJSON(w, 401, map[string]string{"error": "invalid credentials"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err = s.db.ChangePassword(ctx, claims.UserID, string(hash)); err != nil {
		s.internalError(w, err)
		return
	}
	token, err := s.tokens.Issue(user.UserID, user.Email, user.Role, false)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"accessToken": token, "tokenType": "Bearer", "expiresIn": 900})
}
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, 500, map[string]string{"error": "stream unsupported"})
		return
	}
	ch, cancel := s.hub.Subscribe(32)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(200)
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = io.WriteString(w, ": keep-alive\n\n")
			flusher.Flush()
		case e, open := <-ch:
			if !open {
				return
			}
			if e.ID != "" {
				_, _ = io.WriteString(w, "id: "+e.ID+"\n")
			}
			if e.Type != "" {
				_, _ = io.WriteString(w, "event: "+e.Type+"\n")
			}
			_, _ = io.WriteString(w, "data: "+strings.ReplaceAll(string(e.Data), "\n", " ")+"\n\n")
			flusher.Flush()
		}
	}
}
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeJSON(w, 401, map[string]string{"error": "bearer token required"})
			return
		}
		claims, err := s.tokens.Parse(parts[1])
		if err != nil {
			writeJSON(w, 401, map[string]string{"error": "invalid access token"})
			return
		}
		if claims.MustChangePassword && r.URL.Path != "/api/v1/auth/change-password" && r.URL.Path != "/api/v1/auth/me" {
			writeJSON(w, 403, map[string]string{"error": "password change required"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey, claims)))
	})
}
func (s *Server) deviceRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.ingestLimit.allow(r) {
			writeJSON(w, 429, map[string]string{"error": "rate limit exceeded"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, s.bodyLimit)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON request"})
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "request must contain one JSON value"})
		return false
	}
	return true
}
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				s.logger.Error("request panic recovered")
				writeJSON(w, 500, map[string]string{"error": "internal server error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.origin != "" && origin != s.origin {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if origin != "" && origin == s.origin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.logger.Error("request failed", "error", err)
	writeJSON(w, 500, map[string]string{"error": "internal server error"})
}
func pagination(r *http.Request) (int, int) {
	skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if skip < 0 {
		skip = 0
	}
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	return skip, limit
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) tokenMatches(deviceID, sourceType, token string) bool {
	var expected string
	var ok bool
	switch sourceType {
	case "simulated":
		_, allowed := s.simulatedDeviceIDs[deviceID]
		if deviceID != "sim-01" && !allowed {
			return false
		}
		expected, ok = s.deviceTokens["sim-01"]
	case "vm":
		if deviceID != "kali-01" && deviceID != "linux-01" && deviceID != "linux-02" && deviceID != "windows-01" {
			return false
		}
		expected, ok = s.deviceTokens[deviceID]
	default:
		return false
	}
	if !ok {
		return false
	}
	a := sha256.Sum256([]byte(expected))
	b := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
