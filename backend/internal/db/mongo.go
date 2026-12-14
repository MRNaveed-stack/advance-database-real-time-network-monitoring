package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"rms/backend/internal/models"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

type Mongo struct {
	client             *mongo.Client
	database           *mongo.Database
	liveFeedCollection string
	metricsCollection  string
}

func Connect(ctx context.Context, uri, name string) (*Mongo, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(8 * time.Second))
	if err != nil {
		return nil, err
	}
	if err = client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	return &Mongo{client: client, database: client.Database(name)}, nil
}
func (m *Mongo) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }
func (m *Mongo) Ping(ctx context.Context) error  { return m.client.Ping(ctx, nil) }
func (m *Mongo) metricsCollectionName() string {
	if m.metricsCollection != "" {
		return m.metricsCollection
	}
	return "metrics"
}
func (m *Mongo) Ready(ctx context.Context) error {
	var hello struct {
		SetName           string `bson:"setName"`
		IsWritablePrimary bool   `bson:"isWritablePrimary"`
	}
	if err := m.database.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return err
	}
	if hello.SetName == "" || !hello.IsWritablePrimary {
		return errors.New("MongoDB replica set primary is not ready")
	}
	return nil
}
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validDeviceStatus(status string) bool {
	return status == "up" || status == "degraded" || status == "down" || status == "unknown"
}

func isDemoHeartbeat(device telemetry.Device) bool {
	return device.SourceType == "simulated" && ((telemetry.IsDemoDeviceID(device.DeviceID) && device.DemoSeed == telemetry.DemoSeedMarker) || (telemetry.IsBulkSimDeviceID(device.DeviceID) && device.DemoSeed == telemetry.BulkDatasetMarker))
}

func demoIncidentCorrelationKey(deviceID, metricName string) string {
	switch deviceID + ":" + metricName {
	case "demo-router-01:cpuUsage", "demo-router-02:packetLossPct":
		return "demo:core-performance"
	case "demo-switch-01:latencyMs", "demo-switch-02:memoryUsage":
		return "demo:switch-pressure"
	case "demo-server-01:availability":
		return "demo:app-availability"
	default:
		return deviceID + ":" + metricName
	}
}

func (m *Mongo) Register(ctx context.Context, token string, d telemetry.Device) error {
	d.DeviceID = strings.TrimSpace(d.DeviceID)
	d.Name = strings.TrimSpace(d.Name)
	if d.DeviceType == "" {
		d.DeviceType = "vm"
	}
	if d.SourceType == "" {
		d.SourceType = "vm"
	}
	if d.Tags == nil {
		d.Tags = []string{}
	}
	now := time.Now().UTC()
	d.Schema = 1
	status := "up"
	if isDemoHeartbeat(d) && validDeviceStatus(d.Status) {
		status = d.Status
	}
	set := bson.D{{Key: "name", Value: d.Name}, {Key: "deviceType", Value: d.DeviceType}, {Key: "sourceType", Value: d.SourceType}, {Key: "hostname", Value: d.Hostname}, {Key: "tags", Value: d.Tags}, {Key: "ingestTokenHash", Value: tokenHash(token)}, {Key: "lastSeenAt", Value: now}, {Key: "status", Value: status}, {Key: "schemaVersion", Value: 1}}
	if isDemoHeartbeat(d) {
		set = append(set, bson.E{Key: "demoSeed", Value: d.DemoSeed})
	}
	if d.Location != nil {
		set = append(set, bson.E{Key: "location", Value: d.Location})
	}
	_, err := m.database.Collection("devices").UpdateOne(ctx, bson.D{{Key: "deviceId", Value: d.DeviceID}}, bson.D{{Key: "$set", Value: set}, {Key: "$setOnInsert", Value: bson.D{{Key: "createdAt", Value: now}}}}, options.UpdateOne().SetUpsert(true))
	if err != nil {
		return err
	}
	for _, iface := range d.Interfaces {
		interfaceID := iface.InterfaceID
		if interfaceID == "" {
			interfaceID = d.DeviceID + "-" + iface.Name
		}
		interfaceSet := bson.D{{Key: "deviceId", Value: d.DeviceID}, {Key: "deviceName", Value: d.Name}, {Key: "name", Value: iface.Name}, {Key: "state", Value: iface.State}, {Key: "updatedAt", Value: iface.UpdatedAt}, {Key: "schemaVersion", Value: 1}}
		if iface.MACAddress != "" {
			interfaceSet = append(interfaceSet, bson.E{Key: "macAddress", Value: iface.MACAddress})
		}
		if iface.IPAddress != "" {
			interfaceSet = append(interfaceSet, bson.E{Key: "ipAddress", Value: iface.IPAddress})
		}
		if iface.Speed > 0 {
			interfaceSet = append(interfaceSet, bson.E{Key: "speed", Value: iface.Speed})
		}
		_, err = m.database.Collection("interfaces").UpdateOne(ctx, bson.D{{Key: "interfaceId", Value: interfaceID}}, bson.D{{Key: "$set", Value: interfaceSet}, {Key: "$setOnInsert", Value: bson.D{{Key: "interfaceId", Value: interfaceID}}}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return err
		}
	}
	return nil
}
func (m *Mongo) authorized(ctx context.Context, token, deviceID string) error {
	if token == "" {
		return store.ErrUnauthorized
	}
	var result struct {
		DeviceID string `bson:"deviceId"`
	}
	err := m.database.Collection("devices").FindOne(ctx, bson.D{{Key: "deviceId", Value: deviceID}, {Key: "ingestTokenHash", Value: tokenHash(token)}}).Decode(&result)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return store.ErrUnauthorized
	}
	return err
}
func (m *Mongo) SaveMetrics(ctx context.Context, token string, b telemetry.MetricsBatch, events []telemetry.Event) error {
	if err := m.authorized(ctx, token, b.Device.DeviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	docs := make([]any, 0, len(b.Metrics))
	for _, item := range b.Metrics {
		metadata := bson.D{{Key: "deviceId", Value: b.Device.DeviceID}, {Key: "sourceType", Value: b.Device.SourceType}, {Key: "metricGroup", Value: "system"}}
		if isDemoHeartbeat(b.Device) {
			metadata = append(metadata, bson.E{Key: "demoSeed", Value: b.Device.DemoSeed}, bson.E{Key: "heartbeatKind", Value: "simulated-heartbeat"})
		} else if b.Scenario == "cascade_failure" {
			metadata = append(metadata, bson.E{Key: "demoSeed", Value: telemetry.DemoSeedMarker})
		}
		doc := bson.D{{Key: "timestamp", Value: item.Timestamp}, {Key: "metadata", Value: metadata}, {Key: "schemaVersion", Value: 1}}
		for key, value := range item.Values() {
			if value != nil {
				doc = append(doc, bson.E{Key: key, Value: *value})
			}
		}
		if item.BandwidthIn != nil {
			doc = append(doc, bson.E{Key: "bandwidthIn", Value: *item.BandwidthIn})
		}
		if item.BandwidthOut != nil {
			doc = append(doc, bson.E{Key: "bandwidthOut", Value: *item.BandwidthOut})
		}
		docs = append(docs, doc)
	}
	// MongoDB does not permit writes to time-series collections inside multi-document
	// transactions. Persist measurements first; keep device heartbeat and related
	// event/incident/alert writes in the transaction below. The capped live-feed mirror
	// is appended after commit because MongoDB also excludes capped collections from transactions.
	if len(docs) > 0 {
		if _, err := m.database.Collection(m.metricsCollectionName()).InsertMany(ctx, docs); err != nil {
			return err
		}
	}
	session, err := m.client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	cascadeKey := ""
	if b.Device.SourceType == "simulated" && b.Scenario == "cascade_failure" && len(b.Metrics) > 0 {
		cascadeKey = "cascade:" + b.Metrics[0].Timestamp.UTC().Format("2006-01-02T15:04")
	}
	result, err := session.WithTransaction(ctx, func(sc context.Context) (any, error) {
		status := "up"
		if isDemoHeartbeat(b.Device) && validDeviceStatus(b.Device.Status) {
			status = b.Device.Status
		}
		_, e := m.database.Collection("devices").UpdateOne(sc, bson.D{{Key: "deviceId", Value: b.Device.DeviceID}}, bson.D{{Key: "$set", Value: bson.D{{Key: "lastSeenAt", Value: now}, {Key: "status", Value: status}}}})
		if e != nil {
			return nil, e
		}
		if e = m.resolveRecoveredSilence(sc, b.Device.DeviceID, now); e != nil {
			return nil, e
		}
		feedEvents := make([]telemetry.Event, 0, len(events))
		for _, event := range events {
			event.DeviceID = b.Device.DeviceID
			event.Schema = 1
			if isDemoHeartbeat(b.Device) || b.Scenario == "cascade_failure" {
				event.DemoSeed = telemetry.DemoSeedMarker
			}
			key := ""
			if cascadeKey != "" {
				key = cascadeKey
			} else if isDemoHeartbeat(b.Device) {
				key = demoIncidentCorrelationKey(b.Device.DeviceID, event.MetricName)
			}
			var feedEvent telemetry.Event
			if feedEvent, e = m.correlateWithKey(sc, event, key); e != nil {
				return nil, e
			}
			feedEvents = append(feedEvents, feedEvent)
		}
		return feedEvents, nil
	})
	if err != nil {
		return err
	}
	if feedEvents, ok := result.([]telemetry.Event); ok {
		m.appendLiveFeed(ctx, feedEvents)
	}
	return nil
}
func (m *Mongo) appendLiveFeed(ctx context.Context, events []telemetry.Event) {
	if len(events) == 0 {
		return
	}
	collection := m.liveFeedCollection
	if collection == "" {
		collection = "live_feed"
	}
	docs := make([]any, 0, len(events))
	for _, event := range events {
		docs = append(docs, event)
	}
	_, _ = m.database.Collection(collection).InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
}

func (m *Mongo) resolveRecoveredSilence(ctx context.Context, deviceID string, now time.Time) error {
	activeStatuses := bson.A{"open", "acknowledged", "investigating"}
	var incident struct {
		IncidentID string   `bson:"incidentId"`
		EventIDs   []string `bson:"eventIds"`
	}
	err := m.database.Collection("incidents").FindOne(ctx, bson.D{
		{Key: "correlationKey", Value: deviceID + ":availability"},
		{Key: "affectedDeviceIds", Value: deviceID},
		{Key: "status", Value: bson.D{{Key: "$in", Value: activeStatuses}}},
	}).Decode(&incident)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(incident.EventIDs) == 0 {
		return nil
	}
	silentEvents, err := m.database.Collection("events").CountDocuments(ctx, bson.D{
		{Key: "eventId", Value: bson.D{{Key: "$in", Value: incident.EventIDs}}},
		{Key: "deviceId", Value: deviceID},
		{Key: "eventType", Value: "device_silent"},
		{Key: "source", Value: "backend"},
	})
	if err != nil || silentEvents == 0 {
		return err
	}
	_, err = m.database.Collection("incidents").UpdateOne(ctx, bson.D{
		{Key: "incidentId", Value: incident.IncidentID},
		{Key: "status", Value: bson.D{{Key: "$in", Value: activeStatuses}}},
	}, bson.D{
		{Key: "$set", Value: bson.D{{Key: "status", Value: "resolved"}, {Key: "resolvedAt", Value: now}, {Key: "lastSeenAt", Value: now}}},
		{Key: "$push", Value: bson.D{{Key: "timeline", Value: bson.D{{Key: "status", Value: "resolved"}, {Key: "at", Value: now}, {Key: "by", Value: "system"}, {Key: "note", Value: "Telemetry resumed; the device reported current data."}}}}},
	})
	if err != nil {
		return err
	}
	_, err = m.database.Collection("alerts").UpdateMany(ctx, bson.D{{Key: "incidentId", Value: incident.IncidentID}, {Key: "state", Value: bson.D{{Key: "$ne", Value: "resolved"}}}}, bson.D{{Key: "$set", Value: bson.D{{Key: "state", Value: "resolved"}}}})
	return err
}

func (m *Mongo) correlate(ctx context.Context, event telemetry.Event) (telemetry.Event, error) {
	return m.correlateWithKey(ctx, event, "")
}

func (m *Mongo) correlateWithKey(ctx context.Context, event telemetry.Event, correlationKey string) (telemetry.Event, error) {
	key := correlationKey
	if key == "" {
		key = event.DeviceID + ":" + event.MetricName
	}
	coll := m.database.Collection("incidents")
	now := event.Timestamp
	var incident models.Incident
	err := coll.FindOne(ctx, bson.D{{Key: "correlationKey", Value: key}, {Key: "status", Value: bson.D{{Key: "$in", Value: bson.A{"open", "acknowledged", "investigating"}}}}}).Decode(&incident)
	if errors.Is(err, mongo.ErrNoDocuments) {
		incident = models.Incident{IncidentID: "inc-" + event.EventID, Title: strings.Title(event.MetricName) + " threshold breach", Description: event.Message, Severity: event.Severity, Status: "open", EventIDs: []string{event.EventID}, AffectedDeviceIDs: []string{event.DeviceID}, FirstSeenAt: now, LastSeenAt: now, CorrelationKey: key, Timeline: []models.TimelineItem{{Status: "open", At: now}}, SchemaVersion: 1, DemoSeed: event.DemoSeed}
		event.IncidentID = incident.IncidentID
		if _, err = coll.InsertOne(ctx, incident); err != nil {
			return telemetry.Event{}, err
		}
	} else if err != nil {
		return telemetry.Event{}, err
	} else {
		event.IncidentID = incident.IncidentID
		_, err = coll.UpdateOne(ctx, bson.D{{Key: "incidentId", Value: incident.IncidentID}}, bson.D{{Key: "$set", Value: bson.D{{Key: "lastSeenAt", Value: now}}}, {Key: "$addToSet", Value: bson.D{{Key: "eventIds", Value: event.EventID}, {Key: "affectedDeviceIds", Value: event.DeviceID}}}, {Key: "$push", Value: bson.D{{Key: "timeline", Value: bson.D{{Key: "status", Value: incident.Status}, {Key: "at", Value: now}}}}}})
		if err != nil {
			return telemetry.Event{}, err
		}
	}
	if _, err = m.database.Collection("events").InsertOne(ctx, event); err != nil {
		return telemetry.Event{}, err
	}
	alert := bson.D{{Key: "alertId", Value: "alert-" + event.EventID}, {Key: "incidentId", Value: event.IncidentID}, {Key: "channel", Value: "dashboard"}, {Key: "state", Value: "queued"}, {Key: "createdAt", Value: now}, {Key: "schemaVersion", Value: 1}}
	if event.DemoSeed != "" {
		alert = append(alert, bson.E{Key: "demoSeed", Value: event.DemoSeed})
	}
	if _, err = m.database.Collection("alerts").InsertOne(ctx, alert); err != nil {
		return telemetry.Event{}, err
	}
	return event, nil
}
func (m *Mongo) SaveLogs(ctx context.Context, token string, b telemetry.LogsBatch) error {
	if err := m.authorized(ctx, token, b.Device.DeviceID); err != nil {
		return err
	}
	docs := make([]any, 0, len(b.Logs))
	for _, l := range b.Logs {
		fields := l.Fields
		if fields == nil {
			fields = map[string]any{}
		}
		doc := bson.D{{Key: "timestamp", Value: l.Timestamp}, {Key: "deviceId", Value: b.Device.DeviceID}, {Key: "source", Value: l.Source}, {Key: "severity", Value: l.Severity}, {Key: "message", Value: l.Message}, {Key: "fields", Value: fields}, {Key: "schemaVersion", Value: 1}}
		if telemetry.IsDemoDeviceID(b.Device.DeviceID) && b.Device.SourceType == "simulated" {
			doc = append(doc, bson.E{Key: "demoSeed", Value: telemetry.DemoSeedMarker})
		}
		docs = append(docs, doc)
	}
	if len(docs) == 0 {
		return nil
	}
	_, err := m.database.Collection("logs").InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	return err
}
func (m *Mongo) ListDevices(ctx context.Context, skip, limit int) ([]telemetry.Device, int64, error) {
	coll := m.database.Collection("devices")
	total, err := coll.CountDocuments(ctx, bson.D{})
	if err != nil {
		return nil, 0, err
	}
	cur, err := coll.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := []telemetry.Device{}
	if err = cur.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
func (m *Mongo) ListIncidents(ctx context.Context, skip, limit int) ([]models.Incident, int64, error) {
	coll := m.database.Collection("incidents")
	total, err := coll.CountDocuments(ctx, bson.D{})
	if err != nil {
		return nil, 0, err
	}
	cur, err := coll.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "lastSeenAt", Value: -1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := []models.Incident{}
	if err = cur.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
func (m *Mongo) Dashboard(ctx context.Context) (models.Dashboard, error) {
	d := models.Dashboard{DevicesByStatus: map[string]int64{"up": 0, "degraded": 0, "down": 0, "unknown": 0}, IncidentsBySeverity: map[string]int64{"critical": 0, "high": 0, "medium": 0, "low": 0}, RecentEvents: []telemetry.Event{}, UpdatedAt: time.Now().UTC()}
	pipeline, err := loadPipeline("dashboard-summary")
	if err != nil {
		return d, err
	}
	cur, err := m.database.Collection("devices").Aggregate(ctx, pipeline)
	if err != nil {
		return d, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return d, cur.Err()
	}
	var result struct {
		DeviceHealth []struct {
			Status string `bson:"status"`
			Count  int64  `bson:"count"`
		} `bson:"deviceHealth"`
		OpenIncidents []struct {
			Counts []struct {
				Severity string `bson:"_id"`
				Count    int64  `bson:"count"`
			} `bson:"counts"`
		} `bson:"openIncidentsBySeverity"`
		Recent []struct {
			Items []telemetry.Event `bson:"items"`
		} `bson:"recentEvents"`
	}
	if err = cur.Decode(&result); err != nil {
		return d, err
	}
	for _, item := range result.DeviceHealth {
		d.DevicesByStatus[item.Status] = item.Count
	}
	for _, facet := range result.OpenIncidents {
		for _, item := range facet.Counts {
			d.IncidentsBySeverity[item.Severity] = item.Count
		}
	}
	if len(result.Recent) > 0 {
		d.RecentEvents = result.Recent[0].Items
	}
	return d, cur.Err()
}
func (m *Mongo) Incident(ctx context.Context, id string) (models.Incident, error) {
	var item models.Incident
	err := m.database.Collection("incidents").FindOne(ctx, bson.D{{Key: "incidentId", Value: id}}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return item, store.ErrNotFound
	}
	return item, err
}
func (m *Mongo) UpdateIncident(ctx context.Context, id string, u models.IncidentUpdate, by string) (models.Incident, error) {
	if u.Status != "" && !validIncidentStatus(u.Status) {
		return models.Incident{}, fmt.Errorf("invalid incident status")
	}
	set := bson.D{}
	if u.Status != "" {
		set = append(set, bson.E{Key: "status", Value: u.Status})
		if u.Status == "resolved" {
			set = append(set, bson.E{Key: "resolvedAt", Value: time.Now().UTC()})
		}
	}
	if u.Assignee != nil {
		set = append(set, bson.E{Key: "assignee", Value: *u.Assignee})
	}
	if len(set) == 0 && u.Note == "" {
		return m.Incident(ctx, id)
	}
	update := bson.D{}
	if len(set) > 0 {
		update = append(update, bson.E{Key: "$set", Value: set})
	}
	if u.Status != "" || u.Note != "" {
		status := u.Status
		if status == "" {
			curr, e := m.Incident(ctx, id)
			if e != nil {
				return curr, e
			}
			status = curr.Status
		}
		item := models.TimelineItem{Status: status, At: time.Now().UTC(), Note: u.Note, By: by}
		update = append(update, bson.E{Key: "$push", Value: bson.D{{Key: "timeline", Value: item}}})
	}
	res, err := m.database.Collection("incidents").UpdateOne(ctx, bson.D{{Key: "incidentId", Value: id}}, update)
	if err != nil {
		return models.Incident{}, err
	}
	if res.MatchedCount == 0 {
		return models.Incident{}, store.ErrNotFound
	}
	return m.Incident(ctx, id)
}
func validIncidentStatus(s string) bool {
	return s == "open" || s == "acknowledged" || s == "investigating" || s == "resolved"
}
func (m *Mongo) Authenticate(ctx context.Context, email string) (models.User, error) {
	var u models.User
	err := m.database.Collection("users").FindOne(ctx, bson.D{{Key: "email", Value: strings.ToLower(strings.TrimSpace(email))}, {Key: "active", Value: bson.D{{Key: "$ne", Value: false}}}}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return u, store.ErrNotFound
	}
	if err == nil {
		now := time.Now().UTC()
		_, err = m.database.Collection("users").UpdateOne(ctx, bson.D{{Key: "userId", Value: u.UserID}}, bson.D{{Key: "$set", Value: bson.D{{Key: "lastLoginAt", Value: now}}}})
		if err == nil {
			u.LastLoginAt = &now
		}
	}
	return u, err
}
func (m *Mongo) ChangePassword(ctx context.Context, userID, passwordHash string) error {
	res, err := m.database.Collection("users").UpdateOne(ctx, bson.D{{Key: "userId", Value: userID}}, bson.D{{Key: "$set", Value: bson.D{{Key: "passwordHash", Value: passwordHash}, {Key: "forcePasswordChange", Value: false}}}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return store.ErrNotFound
	}
	return nil
}
func (m *Mongo) MarkSilent(ctx context.Context, seconds int, onlyDeviceIDs ...string) (int64, error) {
	cutoff := time.Now().UTC().Add(-time.Duration(seconds) * time.Second)
	devices := m.database.Collection("devices")
	filter := bson.D{{Key: "status", Value: bson.D{{Key: "$ne", Value: "down"}}}, {Key: "lastSeenAt", Value: bson.D{{Key: "$lt", Value: cutoff}}}, {Key: "demoSeed", Value: bson.D{{Key: "$nin", Value: bson.A{telemetry.DemoSeedMarker, telemetry.BulkDatasetMarker}}}}}
	if len(onlyDeviceIDs) > 0 {
		filter = append(filter, bson.E{Key: "deviceId", Value: bson.D{{Key: "$in", Value: onlyDeviceIDs}}})
	}
	cursor, err := devices.Find(ctx, filter, options.Find().SetProjection(bson.D{{Key: "deviceId", Value: 1}, {Key: "demoSeed", Value: 1}}))
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)
	var stale []struct {
		DeviceID string `bson:"deviceId"`
		DemoSeed string `bson:"demoSeed"`
	}
	if err = cursor.All(ctx, &stale); err != nil {
		return 0, err
	}
	var marked int64
	for _, device := range stale {
		session, startErr := m.client.StartSession()
		if startErr != nil {
			return marked, startErr
		}
		result, txErr := session.WithTransaction(ctx, func(sc context.Context) (any, error) {
			res, updateErr := devices.UpdateOne(sc, bson.D{{Key: "deviceId", Value: device.DeviceID}, {Key: "status", Value: bson.D{{Key: "$ne", Value: "down"}}}, {Key: "lastSeenAt", Value: bson.D{{Key: "$lt", Value: cutoff}}}, {Key: "demoSeed", Value: bson.D{{Key: "$nin", Value: bson.A{telemetry.DemoSeedMarker, telemetry.BulkDatasetMarker}}}}}, bson.D{{Key: "$set", Value: bson.D{{Key: "status", Value: "down"}}}})
			if updateErr != nil || res.ModifiedCount == 0 {
				return int64(0), updateErr
			}
			now := time.Now().UTC()
			event := telemetry.Event{EventID: fmt.Sprintf("evt-silent-%s-%d", device.DeviceID, now.UnixNano()), DeviceID: device.DeviceID, Timestamp: now, EventType: "device_silent", MetricName: "availability", Observed: 0, Threshold: 99, Message: fmt.Sprintf("Device missed telemetry for more than %d seconds", seconds), Source: "backend", Severity: "critical", Schema: 1, DemoSeed: device.DemoSeed}
			feedEvent, correlateErr := m.correlate(sc, event)
			if correlateErr != nil {
				return nil, correlateErr
			}
			return feedEvent, nil
		})
		session.EndSession(ctx)
		if txErr != nil {
			return marked, txErr
		}
		if feedEvent, ok := result.(telemetry.Event); ok {
			marked++
			m.appendLiveFeed(ctx, []telemetry.Event{feedEvent})
		}
	}
	return marked, nil
}
