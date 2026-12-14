package db

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"rms/backend/internal/models"
	"rms/shared/telemetry"
)

func TestLocalMongoIntegration(t *testing.T) {
	uri := os.Getenv("RMS_MONGODB_URI")
	if uri == "" {
		t.Skip("set RMS_MONGODB_URI to run the local MongoDB integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m, err := Connect(ctx, uri, "rms")
	if err != nil {
		t.Fatalf("connect to local MongoDB: %v", err)
	}
	defer m.Close(context.Background())
	if err := m.Ready(ctx); err != nil {
		t.Fatalf("replica set readiness: %v", err)
	}

	id := fmt.Sprintf("integration-%d", time.Now().UnixNano())
	feedCollection := fmt.Sprintf("live_feed_it_%d", time.Now().UnixNano())
	metricsCollection := fmt.Sprintf("metrics_it_%d", time.Now().UnixNano())
	if err := m.database.RunCommand(ctx, bson.D{{Key: "create", Value: feedCollection}, {Key: "capped", Value: true}, {Key: "size", Value: 1048576}, {Key: "max", Value: 100}}).Err(); err != nil {
		t.Fatalf("create isolated integration live feed: %v", err)
	}
	if err := m.database.CreateCollection(ctx, metricsCollection, options.CreateCollection().SetTimeSeriesOptions(options.TimeSeries().SetTimeField("timestamp").SetMetaField("metadata").SetGranularity("seconds"))); err != nil {
		t.Fatalf("create isolated integration metrics collection: %v", err)
	}
	m.liveFeedCollection = feedCollection
	m.metricsCollection = metricsCollection
	token := fmt.Sprintf("local-test-token-%d-not-a-secret", time.Now().UnixNano())
	firstEventID, secondEventID := id+"-event-1", id+"-event-2"
	correlationKey := id + ":cpuUsage"
	cleanup := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_ = m.database.Collection(metricsCollection).Drop(cleanupCtx)
		_, _ = m.database.Collection("logs").DeleteMany(cleanupCtx, bson.D{{Key: "deviceId", Value: id}})
		_, _ = m.database.Collection("events").DeleteMany(cleanupCtx, bson.D{{Key: "deviceId", Value: id}})
		_, _ = m.database.Collection("alerts").DeleteMany(cleanupCtx, bson.D{{Key: "incidentId", Value: bson.D{{Key: "$regex", Value: "^inc-" + id}}}})
		_, _ = m.database.Collection("alerts").DeleteMany(cleanupCtx, bson.D{{Key: "incidentId", Value: bson.D{{Key: "$regex", Value: "^inc-evt-silent-" + id}}}})
		_, _ = m.database.Collection("incidents").DeleteMany(cleanupCtx, bson.D{{Key: "correlationKey", Value: bson.D{{Key: "$in", Value: bson.A{correlationKey, id + ":availability"}}}}})
		_, _ = m.database.Collection("devices").DeleteOne(cleanupCtx, bson.D{{Key: "deviceId", Value: id}})
		_, _ = m.database.Collection("devices").DeleteOne(cleanupCtx, bson.D{{Key: "deviceId", Value: id + "-marked-simulator"}})
		_ = m.database.Collection(feedCollection).Drop(cleanupCtx)
	}
	defer cleanup()

	device := telemetry.Device{DeviceID: id, Name: "Local Integration Device", DeviceType: "vm", SourceType: "vm", Hostname: "local-test", Schema: 1}
	if err := m.Register(ctx, token, device); err != nil {
		t.Fatalf("register test device: %v", err)
	}
	logAt := time.Now().UTC()
	if err := m.SaveLogs(ctx, token, telemetry.LogsBatch{Device: device, Logs: []telemetry.LogRecord{{Timestamp: logAt, Source: "app", Severity: "critical", Message: "integration synthetic device-down log", Schema: 1}}}); err != nil {
		t.Fatalf("persist device log: %v", err)
	}
	if count, countErr := m.database.Collection("logs").CountDocuments(ctx, bson.D{{Key: "deviceId", Value: id}, {Key: "message", Value: "integration synthetic device-down log"}}); countErr != nil || count != 1 {
		t.Fatalf("expected one searchable device log, count=%d err=%v", count, countErr)
	}

	stream, err := m.database.Collection("events").Watch(ctx, mongo.Pipeline{})
	if err != nil {
		t.Fatalf("open event change stream: %v", err)
	}
	defer stream.Close(context.Background())

	makeBatch := func(at time.Time) telemetry.MetricsBatch {
		cpu, memory, disk := 44.0, 51.0, 47.0
		bandwidthIn, bandwidthOut := 1000.0, 700.0
		latency, loss, availability := 24.0, 0.0, 100.0
		return telemetry.MetricsBatch{Device: device, Metrics: []telemetry.Metrics{{DeviceID: id, Timestamp: at, CPUUsage: &cpu, MemoryUsage: &memory, DiskUsage: &disk, BandwidthIn: &bandwidthIn, BandwidthOut: &bandwidthOut, LatencyMS: &latency, PacketLoss: &loss, Availability: &availability, Schema: 1}}}
	}
	makeEvent := func(eventID string, at time.Time) telemetry.Event {
		return telemetry.Event{EventID: eventID, DeviceID: id, Timestamp: at, EventType: "threshold_breach", MetricName: "cpuUsage", Observed: 95, Threshold: 85, Message: "integration threshold breach", Source: "integration-test", Severity: "high", Schema: 1}
	}

	firstAt := time.Now().UTC()
	if err := m.SaveMetrics(ctx, token, makeBatch(firstAt), []telemetry.Event{makeEvent(firstEventID, firstAt)}); err != nil {
		t.Fatalf("time-series metrics and transactional event ingest: %v", err)
	}
	streamCtx, streamCancel := context.WithTimeout(ctx, 5*time.Second)
	defer streamCancel()
	if !stream.Next(streamCtx) {
		t.Fatalf("event change stream did not receive the committed event: %v", stream.Err())
	}
	if err := stream.Decode(&bson.M{}); err != nil {
		t.Fatalf("decode change stream event: %v", err)
	}

	secondAt := time.Now().UTC()
	if err := m.SaveMetrics(ctx, token, makeBatch(secondAt), []telemetry.Event{makeEvent(secondEventID, secondAt)}); err != nil {
		t.Fatalf("second correlated ingest: %v", err)
	}
	var incident models.Incident
	if err := m.database.Collection("incidents").FindOne(ctx, bson.D{{Key: "correlationKey", Value: correlationKey}}).Decode(&incident); err != nil {
		t.Fatalf("read correlated incident: %v", err)
	}
	if len(incident.EventIDs) != 2 {
		t.Fatalf("expected one incident containing two events, got %d event IDs", len(incident.EventIDs))
	}
	for collection, filter := range map[string]bson.D{
		metricsCollection: {{Key: "metadata.deviceId", Value: id}},
		"events":          {{Key: "deviceId", Value: id}},
		"alerts":          {{Key: "incidentId", Value: incident.IncidentID}},
		feedCollection:    {{Key: "deviceId", Value: id}},
	} {
		count, countErr := m.database.Collection(collection).CountDocuments(ctx, filter)
		if countErr != nil || count < 2 {
			t.Fatalf("expected at least two related %s documents, count=%d err=%v", collection, count, countErr)
		}
	}

	old := time.Now().UTC().Add(-15 * time.Second)
	if _, err := m.database.Collection("devices").UpdateOne(ctx, bson.D{{Key: "deviceId", Value: id}}, bson.D{{Key: "$set", Value: bson.D{{Key: "lastSeenAt", Value: old}, {Key: "status", Value: "up"}}}}); err != nil {
		t.Fatalf("age test heartbeat: %v", err)
	}
	marked, err := m.MarkSilent(ctx, 3, id)
	if err != nil || marked != 1 {
		t.Fatalf("mark silent device and create incident: marked=%d err=%v", marked, err)
	}
	var silent telemetry.Event
	if err := m.database.Collection("events").FindOne(ctx, bson.D{{Key: "deviceId", Value: id}, {Key: "eventType", Value: "device_silent"}}).Decode(&silent); err != nil {
		t.Fatalf("device-silent event was not persisted: %v", err)
	}
	if silent.IncidentID == "" {
		t.Fatal("device-silent event was not linked to an incident")
	}
	if err := m.database.Collection("alerts").FindOne(ctx, bson.D{{Key: "incidentId", Value: silent.IncidentID}}).Err(); err != nil {
		t.Fatalf("device-silent alert was not queued: %v", err)
	}
	if err := m.SaveMetrics(ctx, token, makeBatch(time.Now().UTC()), nil); err != nil {
		t.Fatalf("recovered device heartbeat: %v", err)
	}
	var recovered models.Incident
	if err := m.database.Collection("incidents").FindOne(ctx, bson.D{{Key: "incidentId", Value: silent.IncidentID}}).Decode(&recovered); err != nil {
		t.Fatalf("read recovered silence incident: %v", err)
	}
	if recovered.Status != "resolved" || recovered.ResolvedAt == nil {
		t.Fatalf("recovered device silence incident remains active: status=%s", recovered.Status)
	}
	var recoveredAlert struct {
		State string `bson:"state"`
	}
	if err := m.database.Collection("alerts").FindOne(ctx, bson.D{{Key: "incidentId", Value: silent.IncidentID}}).Decode(&recoveredAlert); err != nil || recoveredAlert.State != "resolved" {
		t.Fatalf("recovered device alert is not resolved: state=%s err=%v", recoveredAlert.State, err)
	}

	markedDemoID := id + "-marked-simulator"
	if _, err := m.database.Collection("devices").InsertOne(ctx, bson.D{
		{Key: "deviceId", Value: markedDemoID}, {Key: "name", Value: "Marked simulator fixture"},
		{Key: "deviceType", Value: "vm"}, {Key: "sourceType", Value: "simulated"},
		{Key: "status", Value: "degraded"}, {Key: "createdAt", Value: time.Now().UTC()},
		{Key: "lastSeenAt", Value: old}, {Key: "demoSeed", Value: telemetry.DemoSeedMarker}, {Key: "schemaVersion", Value: 1},
	}); err != nil {
		t.Fatalf("insert marked simulated fixture: %v", err)
	}
	marked, err = m.MarkSilent(ctx, 3, markedDemoID)
	if err != nil || marked != 0 {
		t.Fatalf("marked simulated fixture should not create a missed-telemetry incident: marked=%d err=%v", marked, err)
	}
	if count, countErr := m.database.Collection("events").CountDocuments(ctx, bson.D{{Key: "deviceId", Value: markedDemoID}, {Key: "eventType", Value: "device_silent"}}); countErr != nil || count != 0 {
		t.Fatalf("marked simulated fixture got a silent event: count=%d err=%v", count, countErr)
	}

	if err := m.SaveMetrics(ctx, "wrong-token", makeBatch(time.Now().UTC()), nil); err == nil {
		t.Fatal("metrics ingest accepted an incorrect device token")
	}
}
