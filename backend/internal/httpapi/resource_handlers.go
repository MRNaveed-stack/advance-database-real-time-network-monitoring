package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
	"rms/backend/internal/auth"
	"rms/backend/internal/models"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

func (s *Server) device(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := s.db.GetDevice(ctx, chi.URLParam(r, "deviceID"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) createDevice(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r)
	if claims.Role != "admin" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "administrator role required"})
		return
	}
	var item telemetry.Device
	if !s.decode(w, r, &item) {
		return
	}
	if err := item.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if err := s.db.CreateDevice(ctx, item); errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "device already exists"})
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	item.Status = "unknown"
	item.CreatedAt = time.Now().UTC()
	item.Schema = 1
	item.Links = nil
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r)
	if claims.Role != "admin" && claims.Role != "operator" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "administrator or operator role required"})
		return
	}
	var update models.DeviceUpdate
	if !s.decode(w, r, &update) {
		return
	}
	if update.Name != nil && strings.TrimSpace(*update.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name cannot be empty"})
		return
	}
	if update.Location != nil {
		if update.Location.Type != "Point" || update.Location.Coordinates[0] < -180 || update.Location.Coordinates[0] > 180 || update.Location.Coordinates[1] < -90 || update.Location.Coordinates[1] > 90 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "location must be a GeoJSON Point with valid longitude/latitude coordinates"})
			return
		}
	}
	if update.LocationLabel != nil && len([]rune(strings.TrimSpace(*update.LocationLabel))) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "location label cannot exceed 200 characters"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	item, err := s.db.UpdateDevice(ctx, chi.URLParam(r, "deviceID"), update)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) geoDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if raw := r.URL.Query().Get("near"); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) != 2 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "near must be longitude,latitude"})
			return
		}
		longitude, err1 := strconv.ParseFloat(parts[0], 64)
		latitude, err2 := strconv.ParseFloat(parts[1], 64)
		maxDistance := 20000.0
		if value := r.URL.Query().Get("maxDistanceMeters"); value != "" {
			var distanceErr error
			maxDistance, distanceErr = strconv.ParseFloat(value, 64)
			if distanceErr != nil {
				err1 = distanceErr
			}
		}
		if err1 != nil || err2 != nil || !finite(longitude) || !finite(latitude) || !finite(maxDistance) || longitude < -180 || longitude > 180 || latitude < -90 || latitude > 90 || maxDistance <= 0 || maxDistance > 200000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "near coordinates or maxDistanceMeters are invalid"})
			return
		}
		items, err := s.db.FindDevicesNear(ctx, longitude, latitude, maxDistance)
		if err != nil {
			s.internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "mode": "near"})
		return
	}
	bbox := strings.Split(r.URL.Query().Get("bbox"), ",")
	if len(bbox) != 4 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide near=longitude,latitude or bbox=west,south,east,north"})
		return
	}
	coords := make([]float64, 4)
	for i, part := range bbox {
		value, err := strconv.ParseFloat(part, 64)
		if err != nil || !finite(value) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bbox must contain four numeric coordinates"})
			return
		}
		coords[i] = value
	}
	west, south, east, north := coords[0], coords[1], coords[2], coords[3]
	if west < -180 || east > 180 || south < -90 || north > 90 || west >= east || south >= north {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bbox coordinates are outside GeoJSON bounds or not ordered"})
		return
	}
	items, err := s.db.FindDevicesWithin(ctx, west, south, east, north)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "mode": "within"})
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func (s *Server) deviceMetrics(w http.ResponseWriter, r *http.Request) {
	from, err := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from must be an RFC3339 timestamp"})
		return
	}
	to, err := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if err != nil || !to.After(from) || to.After(time.Now().Add(5*time.Minute)) || to.Sub(from) > 365*24*time.Hour {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "to must be after from, no more than five minutes in the future, and the range cannot exceed 365 days"})
		return
	}
	requested := r.URL.Query().Get("resolution")
	if requested == "" || requested == "auto" {
		switch {
		case to.Sub(from) <= 24*time.Hour:
			requested = "raw"
		case to.Sub(from) <= 30*24*time.Hour:
			requested = "1h"
		default:
			requested = "1d"
		}
	}
	if requested != "raw" && requested != "1h" && requested != "1d" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "resolution must be auto, raw, 1h, or 1d"})
		return
	}
	if requested == "raw" && to.Sub(from) > 24*time.Hour || requested == "1h" && to.Sub(from) > 30*24*time.Hour {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requested resolution is too fine for this time range"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if _, err = s.db.GetDevice(ctx, chi.URLParam(r, "deviceID")); errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	items, err := s.db.DeviceMetrics(ctx, chi.URLParam(r, "deviceID"), from.UTC(), to.UTC(), requested)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, models.MetricSeries{DeviceID: chi.URLParam(r, "deviceID"), Resolution: requested, Items: items})
}

func (s *Server) deviceInterfaces(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	items, err := s.db.DeviceInterfaces(ctx, chi.URLParam(r, "deviceID"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) deviceLogs(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 256 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "q must be at most 256 characters"})
		return
	}
	from, err := optionalTime(r.URL.Query().Get("from"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from must be an RFC3339 timestamp"})
		return
	}
	to, err := optionalTime(r.URL.Query().Get("to"))
	if err != nil || from != nil && to != nil && !to.After(*from) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "to must be an RFC3339 timestamp after from"})
		return
	}
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := s.db.SearchDeviceLogs(ctx, chi.URLParam(r, "deviceID"), query, from, to, skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) deviceEvents(w http.ResponseWriter, r *http.Request) {
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	items, total, err := s.db.DeviceEvents(ctx, chi.URLParam(r, "deviceID"), skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "skip": skip, "limit": limit})
}

func (s *Server) deviceIncidents(w http.ResponseWriter, r *http.Request) {
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	items, total, err := s.db.DeviceIncidents(ctx, chi.URLParam(r, "deviceID"), skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "skip": skip, "limit": limit})
}

func (s *Server) blastRadius(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	item, err := s.db.BlastRadius(ctx, chi.URLParam(r, "deviceID"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) registerDeviceLinks(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Device-Token")
	var batch telemetry.DeviceLinksBatch
	if !s.decode(w, r, &batch) {
		return
	}
	if batch.DeviceID == "" || !s.tokenMatches(batch.DeviceID, "simulated", token) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid simulated device token"})
		return
	}
	if len(batch.Links) == 0 || len(batch.Links) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "links must contain 1 to 100 items"})
		return
	}
	for _, link := range batch.Links {
		if link.From != batch.DeviceID || link.To == "" || link.To == batch.DeviceID || link.Type != "depends_on" && link.Type != "connects_to" && link.Type != "routes_to" && link.Type != "hosts" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "simulator links must originate from the registered device and use a supported type"})
			return
		}
		if _, allowed := s.simulatedDeviceIDs[link.To]; !allowed {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "simulator links may only target allow-listed simulated devices"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.db.RegisterDeviceLinks(ctx, batch.DeviceID, batch.Links); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceLinks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	items, err := s.db.DeviceLinks(ctx)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) deviceLink(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := s.db.DeviceLink(ctx, chi.URLParam(r, "linkID"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device link not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) createDeviceLink(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin", "operator") {
		return
	}
	var item models.DeviceLink
	if !s.decode(w, r, &item) {
		return
	}
	if !validDeviceLink(item.From, item.To, item.Type) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from, to, and a supported link type are required; a device cannot link to itself"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	created, err := s.db.CreateDeviceLink(ctx, item)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "device link already exists"})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "source or target device not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateDeviceLink(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin", "operator") {
		return
	}
	var update models.DeviceLinkUpdate
	if !s.decode(w, r, &update) {
		return
	}
	if update.To == nil && update.Type == nil || update.To != nil && strings.TrimSpace(*update.To) == "" || update.Type != nil && !supportedLinkType(*update.Type) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide a target device or supported link type"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	item, err := s.db.UpdateDeviceLink(ctx, chi.URLParam(r, "linkID"), update)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device link or target device not found"})
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "device link already exists"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteDeviceLink(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin", "operator") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if err := s.db.DeleteDeviceLink(ctx, chi.URLParam(r, "linkID")); errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device link not found"})
	} else if err != nil {
		s.internalError(w, err)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	settings, err := s.db.GetSettings(ctx)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "global settings are not configured"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) createSettings(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	var input models.SettingsInput
	if !s.decode(w, r, &input) {
		return
	}
	settings := settingsFromInput(input, claimsFrom(r).Email)
	if err := settings.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.db.CreateSettings(ctx, settings); errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "global settings already exist"})
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	s.evaluator.UpdateSettings(settings.Thresholds, settings.ConsecutiveBreaches)
	settings.UpdatedAt = time.Now().UTC()
	writeJSON(w, http.StatusCreated, settings)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	var input models.SettingsInput
	if !s.decode(w, r, &input) {
		return
	}
	settings := settingsFromInput(input, claimsFrom(r).Email)
	if err := settings.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	updated, err := s.db.UpdateSettings(ctx, settings)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "global settings are not configured; create them first"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.evaluator.UpdateSettings(updated.Thresholds, updated.ConsecutiveBreaches)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteSettings(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	if err := s.db.DeleteSettings(ctx); errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "global settings are not configured"})
	} else if err != nil {
		s.internalError(w, err)
	} else {
		defaults := models.DefaultSettings()
		s.evaluator.UpdateSettings(defaults.Thresholds, defaults.ConsecutiveBreaches)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	skip, limit := pagination(r)
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	items, total, err := s.db.ListUsers(ctx, skip, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "skip": skip, "limit": limit})
}

func (s *Server) user(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := s.db.GetUser(ctx, chi.URLParam(r, "userID"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	var input models.UserCreate
	if !s.decode(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if input.Name == "" || !validEmail(input.Email) || !validPassword(input.Password) || !validRole(input.Role) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name, valid email, 12-72 character password, and admin/operator/viewer role are required"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		s.internalError(w, err)
		return
	}
	id, err := randomID("usr-")
	if err != nil {
		s.internalError(w, err)
		return
	}
	active := true
	user := models.User{UserID: id, Name: input.Name, Email: input.Email, Role: input.Role, PasswordHash: string(hash), MustChangePassword: true, Active: &active, CreatedAt: time.Now().UTC()}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if err = s.db.CreateUser(ctx, user); errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "email already exists"})
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	user.PasswordHash = ""
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	id := chi.URLParam(r, "userID")
	claims := claimsFrom(r)
	var update models.UserUpdate
	if !s.decode(w, r, &update) {
		return
	}
	if update.Name != nil && strings.TrimSpace(*update.Name) == "" || update.Email != nil && !validEmail(strings.ToLower(strings.TrimSpace(*update.Email))) || update.Role != nil && !validRole(*update.Role) || update.Password != nil && !validPassword(*update.Password) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user fields are invalid; passwords must be 12-72 characters"})
		return
	}
	if id == claims.UserID && (update.Role != nil && *update.Role != "admin" || update.Active != nil && !*update.Active) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "you cannot remove your own administrator access"})
		return
	}
	if update.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*update.Email))
		update.Email = &email
	}
	if update.Name != nil {
		name := strings.TrimSpace(*update.Name)
		update.Name = &name
	}
	if update.Password != nil {
		hash, err := bcrypt.GenerateFromPassword([]byte(*update.Password), bcrypt.DefaultCost)
		if err != nil {
			s.internalError(w, err)
			return
		}
		value := string(hash)
		update.Password = &value
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	item, err := s.db.UpdateUser(ctx, id, update)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "email already exists"})
		return
	}
	if errors.Is(err, store.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the last active administrator cannot be demoted or disabled"})
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	id := chi.URLParam(r, "userID")
	if id == claimsFrom(r).UserID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "you cannot delete your own account"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.db.DeleteUser(ctx, id); errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if errors.Is(err, store.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the last active administrator cannot be deleted"})
	} else if err != nil {
		s.internalError(w, err)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) queryPerformance(w http.ResponseWriter, r *http.Request) {
	if !requireRoles(w, r, "admin") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	items, err := s.db.QueryPerformance(ctx)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "updatedAt": time.Now().UTC()})
}

func claimsFrom(r *http.Request) auth.Claims {
	claims, _ := r.Context().Value(claimsKey).(auth.Claims)
	return claims
}

func requireRoles(w http.ResponseWriter, r *http.Request, roles ...string) bool {
	role := claimsFrom(r).Role
	for _, allowed := range roles {
		if role == allowed {
			return true
		}
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient role"})
	return false
}

func settingsFromInput(input models.SettingsInput, by string) models.Settings {
	return models.Settings{SettingKey: "global", Thresholds: input.Thresholds, PollingIntervalSeconds: input.PollingIntervalSeconds, ConsecutiveBreaches: input.ConsecutiveBreaches, RetentionPolicy: input.RetentionPolicy, UpdatedAt: time.Now().UTC(), UpdatedBy: by, SchemaVersion: 1}
}

func validRole(role string) bool { return role == "admin" || role == "operator" || role == "viewer" }

func validEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func validPassword(value string) bool { return len(value) >= 12 && len(value) <= 72 }

func randomID(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value[:]), nil
}

func supportedLinkType(value string) bool {
	return value == "depends_on" || value == "connects_to" || value == "routes_to" || value == "hosts"
}

func validDeviceLink(from, to, kind string) bool {
	return strings.TrimSpace(from) != "" && strings.TrimSpace(to) != "" && from != to && supportedLinkType(kind)
}

func optionalTime(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	return &parsed, nil
}
