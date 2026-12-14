package db

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"rms/backend/internal/models"
	"rms/backend/internal/store"
	"rms/shared/telemetry"
)

const globalSettingsKey = "global"

func linkID(from, to, kind string) string { return from + ":" + to + ":" + kind }

func (m *Mongo) GetDevice(ctx context.Context, id string) (telemetry.Device, error) {
	var device telemetry.Device
	err := m.database.Collection("devices").FindOne(ctx, bson.D{{Key: "deviceId", Value: id}}).Decode(&device)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return device, store.ErrNotFound
	}
	return device, err
}

func (m *Mongo) CreateDevice(ctx context.Context, device telemetry.Device) error {
	if _, err := m.GetDevice(ctx, device.DeviceID); err == nil {
		return store.ErrConflict
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if device.Status == "" {
		device.Status = "unknown"
	}
	device.Schema = 1
	device.CreatedAt = time.Now().UTC()
	device.LastSeenAt = nil
	device.Links = nil
	_, err := m.database.Collection("devices").InsertOne(ctx, device)
	if mongo.IsDuplicateKeyError(err) {
		return store.ErrConflict
	}
	return err
}

func (m *Mongo) UpdateDevice(ctx context.Context, id string, update models.DeviceUpdate) (telemetry.Device, error) {
	set := bson.D{}
	if update.Name != nil {
		set = append(set, bson.E{Key: "name", Value: strings.TrimSpace(*update.Name)})
	}
	if update.Hostname != nil {
		set = append(set, bson.E{Key: "hostname", Value: strings.TrimSpace(*update.Hostname)})
	}
	if update.Tags != nil {
		set = append(set, bson.E{Key: "tags", Value: *update.Tags})
	}
	if update.Location != nil {
		set = append(set, bson.E{Key: "location", Value: update.Location})
	}
	if update.LocationLabel != nil {
		set = append(set, bson.E{Key: "locationLabel", Value: strings.TrimSpace(*update.LocationLabel)})
	}
	if len(set) == 0 {
		return telemetry.Device{}, errors.New("at least one device field must be provided")
	}
	result, err := m.database.Collection("devices").UpdateOne(ctx, bson.D{{Key: "deviceId", Value: id}}, bson.D{{Key: "$set", Value: set}})
	if err != nil {
		return telemetry.Device{}, err
	}
	if result.MatchedCount == 0 {
		return telemetry.Device{}, store.ErrNotFound
	}
	return m.GetDevice(ctx, id)
}

func (m *Mongo) FindDevicesNear(ctx context.Context, longitude, latitude, maxDistance float64) ([]telemetry.Device, error) {
	filter := bson.D{{Key: "location", Value: bson.D{{Key: "$near", Value: bson.D{
		{Key: "$geometry", Value: telemetry.GeoJSONPoint{Type: "Point", Coordinates: [2]float64{longitude, latitude}}},
		{Key: "$maxDistance", Value: maxDistance},
	}}}}}
	return m.findGeoDevices(ctx, filter)
}

func (m *Mongo) FindDevicesWithin(ctx context.Context, west, south, east, north float64) ([]telemetry.Device, error) {
	ring := bson.A{bson.A{west, south}, bson.A{east, south}, bson.A{east, north}, bson.A{west, north}, bson.A{west, south}}
	polygon := bson.D{{Key: "type", Value: "Polygon"}, {Key: "coordinates", Value: bson.A{ring}}}
	filter := bson.D{{Key: "location", Value: bson.D{{Key: "$geoWithin", Value: bson.D{{Key: "$geometry", Value: polygon}}}}}}
	return m.findGeoDevices(ctx, filter)
}

func (m *Mongo) findGeoDevices(ctx context.Context, filter bson.D) ([]telemetry.Device, error) {
	cur, err := m.database.Collection("devices").Find(ctx, filter, options.Find().SetLimit(1000).SetProjection(bson.D{{Key: "ingestTokenHash", Value: 0}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	devices := []telemetry.Device{}
	err = cur.All(ctx, &devices)
	return devices, err
}

func (m *Mongo) DeviceMetrics(ctx context.Context, deviceID string, from, to time.Time, resolution string) ([]models.MetricPoint, error) {
	if resolution == "raw" {
		filter := bson.D{{Key: "metadata.deviceId", Value: deviceID}, {Key: "timestamp", Value: bson.D{{Key: "$gte", Value: from}, {Key: "$lte", Value: to}}}}
		type metricDocument struct {
			Metadata struct {
				DeviceID string `bson:"deviceId"`
			} `bson:"metadata"`
			Timestamp    time.Time `bson:"timestamp"`
			CPUUsage     *float64  `bson:"cpuUsage"`
			MemoryUsage  *float64  `bson:"memoryUsage"`
			DiskUsage    *float64  `bson:"diskUsage"`
			BandwidthIn  *float64  `bson:"bandwidthIn"`
			BandwidthOut *float64  `bson:"bandwidthOut"`
			LatencyMS    *float64  `bson:"latencyMs"`
			PacketLoss   *float64  `bson:"packetLossPct"`
			Availability *float64  `bson:"availability"`
			Schema       int       `bson:"schemaVersion"`
		}
		docs := make([]metricDocument, 0)
		for _, collectionName := range []string{"metrics", "metrics_bulk_demo"} {
			cur, err := m.database.Collection(collectionName).Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "timestamp", Value: 1}}).SetLimit(10000))
			if err != nil {
				return nil, err
			}
			var collectionDocs []metricDocument
			err = cur.All(ctx, &collectionDocs)
			_ = cur.Close(ctx)
			if err != nil {
				return nil, err
			}
			docs = append(docs, collectionDocs...)
		}
		sort.Slice(docs, func(i, j int) bool { return docs[i].Timestamp.Before(docs[j].Timestamp) })
		if len(docs) > 10000 {
			docs = docs[:10000]
		}
		items := make([]models.MetricPoint, 0, len(docs))
		for _, doc := range docs {
			items = append(items, models.MetricPoint{DeviceID: doc.Metadata.DeviceID, Timestamp: doc.Timestamp, CPUUsage: doc.CPUUsage, MemoryUsage: doc.MemoryUsage, DiskUsage: doc.DiskUsage, BandwidthIn: doc.BandwidthIn, BandwidthOut: doc.BandwidthOut, LatencyMS: doc.LatencyMS, PacketLoss: doc.PacketLoss, Availability: doc.Availability, SchemaVersion: doc.Schema})
		}
		return items, nil
	}

	collection := ""
	if resolution == "1h" {
		collection = "metrics_rollup_1h"
	} else if resolution == "1d" {
		collection = "metrics_rollup_1d"
	} else {
		return nil, errors.New("unsupported metric resolution")
	}
	filter := bson.D{{Key: "deviceId", Value: deviceID}, {Key: "timestamp", Value: bson.D{{Key: "$gte", Value: from}, {Key: "$lte", Value: to}}}}
	cur, err := m.database.Collection(collection).Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "timestamp", Value: 1}}).SetLimit(10000))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []struct {
		DeviceID        string    `bson:"deviceId"`
		Timestamp       time.Time `bson:"timestamp"`
		SampleCount     int64     `bson:"sampleCount"`
		CPUAvg          *float64  `bson:"cpuAvg"`
		MemoryAvg       *float64  `bson:"memoryAvg"`
		DiskAvg         *float64  `bson:"diskAvg"`
		BandwidthInAvg  *float64  `bson:"bandwidthInAvg"`
		BandwidthOutAvg *float64  `bson:"bandwidthOutAvg"`
		LatencyAvg      *float64  `bson:"latencyAvg"`
		PacketLossAvg   *float64  `bson:"packetLossAvg"`
		AvailabilityAvg *float64  `bson:"availabilityAvg"`
		Schema          int       `bson:"schemaVersion"`
	}
	if err = cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	items := make([]models.MetricPoint, 0, len(docs))
	for _, doc := range docs {
		items = append(items, models.MetricPoint{DeviceID: doc.DeviceID, Timestamp: doc.Timestamp, CPUUsage: doc.CPUAvg, MemoryUsage: doc.MemoryAvg, DiskUsage: doc.DiskAvg, BandwidthIn: doc.BandwidthInAvg, BandwidthOut: doc.BandwidthOutAvg, LatencyMS: doc.LatencyAvg, PacketLoss: doc.PacketLossAvg, Availability: doc.AvailabilityAvg, SampleCount: doc.SampleCount, SchemaVersion: doc.Schema})
	}
	return items, nil
}

func (m *Mongo) DeviceInterfaces(ctx context.Context, deviceID string) ([]models.DeviceInterface, error) {
	cur, err := m.database.Collection("interfaces").Find(ctx, bson.D{{Key: "deviceId", Value: deviceID}}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}).SetLimit(100))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	items := []models.DeviceInterface{}
	err = cur.All(ctx, &items)
	return items, err
}

func (m *Mongo) SearchDeviceLogs(ctx context.Context, deviceID, query string, from, to *time.Time, skip, limit int) (models.LogPage, error) {
	filter := bson.D{{Key: "deviceId", Value: deviceID}}
	if query != "" {
		filter = append(filter, bson.E{Key: "$text", Value: bson.D{{Key: "$search", Value: query}}})
	}
	window := bson.D{}
	if from != nil {
		window = append(window, bson.E{Key: "$gte", Value: *from})
	}
	if to != nil {
		window = append(window, bson.E{Key: "$lte", Value: *to})
	}
	if len(window) > 0 {
		filter = append(filter, bson.E{Key: "timestamp", Value: window})
	}
	coll := m.database.Collection("logs")
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return models.LogPage{}, err
	}
	cur, err := coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "timestamp", Value: -1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return models.LogPage{}, err
	}
	defer cur.Close(ctx)
	items := []models.LogEntry{}
	if err = cur.All(ctx, &items); err != nil {
		return models.LogPage{}, err
	}
	return models.LogPage{Items: items, Total: total, Skip: skip, Limit: limit}, nil
}

func (m *Mongo) DeviceEvents(ctx context.Context, deviceID string, skip, limit int) ([]telemetry.Event, int64, error) {
	return m.listEvents(ctx, bson.D{{Key: "deviceId", Value: deviceID}}, skip, limit)
}

func (m *Mongo) listEvents(ctx context.Context, filter bson.D, skip, limit int) ([]telemetry.Event, int64, error) {
	coll := m.database.Collection("events")
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "timestamp", Value: -1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := []telemetry.Event{}
	if err = cur.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (m *Mongo) DeviceIncidents(ctx context.Context, deviceID string, skip, limit int) ([]models.Incident, int64, error) {
	coll := m.database.Collection("incidents")
	filter := bson.D{{Key: "affectedDeviceIds", Value: deviceID}}
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "lastSeenAt", Value: -1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := []models.Incident{}
	err = cur.All(ctx, &items)
	return items, total, err
}

func (m *Mongo) DeviceLinks(ctx context.Context) ([]models.DeviceLink, error) {
	cur, err := m.database.Collection("device_links").Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "from", Value: 1}, {Key: "to", Value: 1}}).SetLimit(5000))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	items := []models.DeviceLink{}
	err = cur.All(ctx, &items)
	return items, err
}

func (m *Mongo) DeviceLink(ctx context.Context, id string) (models.DeviceLink, error) {
	var item models.DeviceLink
	err := m.database.Collection("device_links").FindOne(ctx, bson.D{{Key: "linkId", Value: id}}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return item, store.ErrNotFound
	}
	return item, err
}

func (m *Mongo) CreateDeviceLink(ctx context.Context, item models.DeviceLink) (models.DeviceLink, error) {
	if _, err := m.GetDevice(ctx, item.From); err != nil {
		return item, err
	}
	if _, err := m.GetDevice(ctx, item.To); err != nil {
		return item, err
	}
	item.LinkID = linkID(item.From, item.To, item.Type)
	item.CreatedAt = time.Now().UTC()
	item.SchemaVersion = 1
	if _, err := m.database.Collection("device_links").InsertOne(ctx, item); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return models.DeviceLink{}, store.ErrConflict
		}
		return models.DeviceLink{}, err
	}
	return item, nil
}

func (m *Mongo) UpdateDeviceLink(ctx context.Context, id string, update models.DeviceLinkUpdate) (models.DeviceLink, error) {
	item, err := m.DeviceLink(ctx, id)
	if err != nil {
		return item, err
	}
	if update.To != nil {
		item.To = *update.To
	}
	if update.Type != nil {
		item.Type = *update.Type
	}
	if item.To == item.From || item.Type != "depends_on" && item.Type != "connects_to" && item.Type != "routes_to" && item.Type != "hosts" {
		return models.DeviceLink{}, errors.New("device link must connect distinct devices using a supported type")
	}
	if _, err = m.GetDevice(ctx, item.To); err != nil {
		return item, err
	}
	newID := linkID(item.From, item.To, item.Type)
	_, err = m.database.Collection("device_links").UpdateOne(ctx, bson.D{{Key: "linkId", Value: id}}, bson.D{{Key: "$set", Value: bson.D{{Key: "linkId", Value: newID}, {Key: "to", Value: item.To}, {Key: "type", Value: item.Type}}}})
	if mongo.IsDuplicateKeyError(err) {
		return models.DeviceLink{}, store.ErrConflict
	}
	if err != nil {
		return models.DeviceLink{}, err
	}
	item.LinkID = newID
	return item, nil
}

func (m *Mongo) DeleteDeviceLink(ctx context.Context, id string) error {
	result, err := m.database.Collection("device_links").DeleteOne(ctx, bson.D{{Key: "linkId", Value: id}})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (m *Mongo) RegisterDeviceLinks(ctx context.Context, deviceID string, links []telemetry.DeviceLink) error {
	for _, link := range links {
		if link.From != deviceID || link.To == deviceID || link.From == "" || link.To == "" || link.Type == "" {
			return errors.New("registered links must be directed from the authenticated device and include a target and type")
		}
		if _, err := m.GetDevice(ctx, link.To); err != nil {
			return err
		}
		item := models.DeviceLink{LinkID: linkID(link.From, link.To, link.Type), From: link.From, To: link.To, Type: link.Type, CreatedAt: time.Now().UTC(), SchemaVersion: 1}
		_, err := m.database.Collection("device_links").UpdateOne(ctx, bson.D{{Key: "from", Value: item.From}, {Key: "to", Value: item.To}, {Key: "type", Value: item.Type}}, bson.D{{Key: "$setOnInsert", Value: item}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *Mongo) BlastRadius(ctx context.Context, deviceID string) (models.BlastRadius, error) {
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.D{{Key: "deviceId", Value: deviceID}}}},
		bson.D{{Key: "$graphLookup", Value: bson.D{{Key: "from", Value: "device_links"}, {Key: "startWith", Value: "$deviceId"}, {Key: "connectFromField", Value: "to"}, {Key: "connectToField", Value: "from"}, {Key: "as", Value: "links"}, {Key: "maxDepth", Value: 32}, {Key: "depthField", Value: "depth"}}}},
		bson.D{{Key: "$project", Value: bson.D{{Key: "_id", Value: 0}, {Key: "deviceId", Value: 1}, {Key: "links", Value: 1}}}},
	}
	cur, err := m.database.Collection("devices").Aggregate(ctx, pipeline)
	if err != nil {
		return models.BlastRadius{}, err
	}
	defer cur.Close(ctx)
	var result struct {
		DeviceID string              `bson:"deviceId"`
		Links    []models.DeviceLink `bson:"links"`
	}
	if !cur.Next(ctx) {
		if err = cur.Err(); err != nil {
			return models.BlastRadius{}, err
		}
		return models.BlastRadius{}, store.ErrNotFound
	}
	if err = cur.Decode(&result); err != nil {
		return models.BlastRadius{}, err
	}
	affected := make(map[string]struct{}, len(result.Links))
	for _, link := range result.Links {
		affected[link.To] = struct{}{}
	}
	ids := make([]string, 0, len(affected))
	for id := range affected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if result.Links == nil {
		result.Links = []models.DeviceLink{}
	}
	return models.BlastRadius{DeviceID: result.DeviceID, AffectedDeviceIDs: ids, Links: result.Links}, cur.Err()
}

func (m *Mongo) GetSettings(ctx context.Context) (models.Settings, error) {
	var settings models.Settings
	err := m.database.Collection("settings").FindOne(ctx, bson.D{{Key: "settingKey", Value: globalSettingsKey}}).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return settings, store.ErrNotFound
	}
	return settings, err
}

func (m *Mongo) CreateSettings(ctx context.Context, settings models.Settings) error {
	settings.SettingKey = globalSettingsKey
	settings.SchemaVersion = 1
	settings.UpdatedAt = time.Now().UTC()
	_, err := m.database.Collection("settings").InsertOne(ctx, settings)
	if mongo.IsDuplicateKeyError(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}
	return m.applyRetention(ctx, settings.RetentionPolicy)
}

func (m *Mongo) UpdateSettings(ctx context.Context, settings models.Settings) (models.Settings, error) {
	settings.SettingKey = globalSettingsKey
	settings.SchemaVersion = 1
	settings.UpdatedAt = time.Now().UTC()
	result, err := m.database.Collection("settings").ReplaceOne(ctx, bson.D{{Key: "settingKey", Value: globalSettingsKey}}, settings)
	if err != nil {
		return models.Settings{}, err
	}
	if result.MatchedCount == 0 {
		return models.Settings{}, store.ErrNotFound
	}
	if err = m.applyRetention(ctx, settings.RetentionPolicy); err != nil {
		return models.Settings{}, err
	}
	return settings, nil
}

func (m *Mongo) DeleteSettings(ctx context.Context) error {
	result, err := m.database.Collection("settings").DeleteOne(ctx, bson.D{{Key: "settingKey", Value: globalSettingsKey}})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return store.ErrNotFound
	}
	return m.applyRetention(ctx, models.RetentionPolicy{MetricsDays: 30, LogsDays: 14})
}

func (m *Mongo) applyRetention(ctx context.Context, policy models.RetentionPolicy) error {
	metricSeconds := int64(policy.MetricsDays) * 24 * 60 * 60
	if err := m.database.RunCommand(ctx, bson.D{{Key: "collMod", Value: "metrics"}, {Key: "expireAfterSeconds", Value: metricSeconds}}).Err(); err != nil {
		return err
	}
	if err := m.database.RunCommand(ctx, bson.D{{Key: "collMod", Value: "metrics_bulk_demo"}, {Key: "expireAfterSeconds", Value: metricSeconds}}).Err(); err != nil {
		return err
	}
	logSeconds := int64(policy.LogsDays) * 24 * 60 * 60
	return m.database.RunCommand(ctx, bson.D{{Key: "collMod", Value: "logs"}, {Key: "index", Value: bson.D{{Key: "keyPattern", Value: bson.D{{Key: "timestamp", Value: 1}}}, {Key: "expireAfterSeconds", Value: logSeconds}}}}).Err()
}

func (m *Mongo) ListUsers(ctx context.Context, skip, limit int) ([]models.User, int64, error) {
	coll := m.database.Collection("users")
	total, err := coll.CountDocuments(ctx, bson.D{})
	if err != nil {
		return nil, 0, err
	}
	cur, err := coll.Find(ctx, bson.D{}, options.Find().SetProjection(bson.D{{Key: "passwordHash", Value: 0}}).SetSort(bson.D{{Key: "name", Value: 1}}).SetSkip(int64(skip)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := []models.User{}
	if err = cur.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (m *Mongo) GetUser(ctx context.Context, id string) (models.User, error) {
	var user models.User
	err := m.database.Collection("users").FindOne(ctx, bson.D{{Key: "userId", Value: id}}, options.FindOne().SetProjection(bson.D{{Key: "passwordHash", Value: 0}})).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return user, store.ErrNotFound
	}
	return user, err
}

func (m *Mongo) CreateUser(ctx context.Context, user models.User) error {
	if user.Active == nil {
		active := true
		user.Active = &active
	}
	user.CreatedAt = time.Now().UTC()
	_, err := m.database.Collection("users").InsertOne(ctx, user)
	if mongo.IsDuplicateKeyError(err) {
		return store.ErrConflict
	}
	return err
}

func (m *Mongo) UpdateUser(ctx context.Context, id string, update models.UserUpdate) (models.User, error) {
	current, err := m.userWithHash(ctx, id)
	if err != nil {
		return models.User{}, err
	}
	set := bson.D{}
	if update.Name != nil {
		set = append(set, bson.E{Key: "name", Value: strings.TrimSpace(*update.Name)})
	}
	if update.Email != nil {
		set = append(set, bson.E{Key: "email", Value: strings.ToLower(strings.TrimSpace(*update.Email))})
	}
	if update.Password != nil {
		set = append(set, bson.E{Key: "passwordHash", Value: *update.Password}, bson.E{Key: "forcePasswordChange", Value: true})
	}
	if update.Role != nil {
		set = append(set, bson.E{Key: "role", Value: *update.Role})
	}
	if update.Active != nil {
		set = append(set, bson.E{Key: "active", Value: *update.Active})
	}
	if update.MustChangePassword != nil {
		set = append(set, bson.E{Key: "forcePasswordChange", Value: *update.MustChangePassword})
	}
	if len(set) == 0 {
		return m.GetUser(ctx, id)
	}
	removesAdmin := current.Role == "admin" && (update.Role != nil && *update.Role != "admin" || update.Active != nil && !*update.Active)
	if removesAdmin {
		if err = m.ensureAdminRemains(ctx, id); err != nil {
			return models.User{}, err
		}
	}
	_, err = m.database.Collection("users").UpdateOne(ctx, bson.D{{Key: "userId", Value: id}}, bson.D{{Key: "$set", Value: set}})
	if mongo.IsDuplicateKeyError(err) {
		return models.User{}, store.ErrConflict
	}
	if err != nil {
		return models.User{}, err
	}
	return m.GetUser(ctx, id)
}

func (m *Mongo) DeleteUser(ctx context.Context, id string) error {
	user, err := m.userWithHash(ctx, id)
	if err != nil {
		return err
	}
	if user.Role == "admin" && (user.Active == nil || *user.Active) {
		if err = m.ensureAdminRemains(ctx, id); err != nil {
			return err
		}
	}
	result, err := m.database.Collection("users").DeleteOne(ctx, bson.D{{Key: "userId", Value: id}})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (m *Mongo) userWithHash(ctx context.Context, id string) (models.User, error) {
	var user models.User
	err := m.database.Collection("users").FindOne(ctx, bson.D{{Key: "userId", Value: id}}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return user, store.ErrNotFound
	}
	return user, err
}

func (m *Mongo) ensureAdminRemains(ctx context.Context, removingID string) error {
	count, err := m.database.Collection("users").CountDocuments(ctx, bson.D{{Key: "userId", Value: bson.D{{Key: "$ne", Value: removingID}}}, {Key: "role", Value: "admin"}, {Key: "active", Value: bson.D{{Key: "$ne", Value: false}}}})
	if err != nil {
		return err
	}
	if count == 0 {
		return store.ErrLastAdministrator
	}
	return nil
}

func (m *Mongo) QueryPerformance(ctx context.Context) ([]models.QueryPlanComparison, error) {
	now := time.Now().UTC()
	specs := []struct {
		name, collection, index string
		filter                  bson.D
		sort                    bson.D
	}{
		{"non-up devices", "devices", "idx_devices_non_up", bson.D{{Key: "status", Value: bson.D{{Key: "$in", Value: bson.A{"down", "degraded", "unknown"}}}}}, bson.D{{Key: "name", Value: 1}}},
		{"device metric history (isolated copy)", "metrics_query_demo", "idx_query_demo_device_time", bson.D{{Key: "metadata.deviceId", Value: "bulk-sim-01"}, {Key: "timestamp", Value: bson.D{{Key: "$gte", Value: now.Add(-24 * time.Hour)}}}}, bson.D{{Key: "timestamp", Value: -1}}},
		{"open high-severity incidents", "incidents", "idx_incidents_status_severity_seen", bson.D{{Key: "status", Value: "open"}, {Key: "severity", Value: "high"}}, bson.D{{Key: "lastSeenAt", Value: -1}}},
		{"device log history", "logs", "idx_logs_device_time", bson.D{{Key: "deviceId", Value: "router-01"}, {Key: "timestamp", Value: bson.D{{Key: "$gte", Value: now.Add(-24 * time.Hour)}}}}, bson.D{{Key: "timestamp", Value: -1}}},
	}
	results := make([]models.QueryPlanComparison, 0, len(specs))
	for _, spec := range specs {
		withIndex, err := m.explainFind(ctx, spec.collection, spec.filter, spec.sort, spec.index)
		if err != nil {
			return nil, fmt.Errorf("explain %s with index: %w", spec.name, err)
		}
		natural, err := m.explainFind(ctx, spec.collection, spec.filter, spec.sort, bson.D{{Key: "$natural", Value: 1}})
		if err != nil {
			return nil, fmt.Errorf("explain %s natural scan: %w", spec.name, err)
		}
		results = append(results, models.QueryPlanComparison{Name: spec.name, Collection: spec.collection, IndexName: spec.index, WithIndex: withIndex, NaturalScan: natural})
	}
	return results, nil
}

func (m *Mongo) explainFind(ctx context.Context, collection string, filter, sortSpec bson.D, hint any) (models.QueryPlanStats, error) {
	command := bson.D{{Key: "explain", Value: bson.D{{Key: "find", Value: collection}, {Key: "filter", Value: filter}, {Key: "sort", Value: sortSpec}, {Key: "limit", Value: 100}, {Key: "hint", Value: hint}}}, {Key: "verbosity", Value: "executionStats"}}
	var response struct {
		ExecutionStats models.QueryPlanStats `bson:"executionStats"`
	}
	err := m.database.RunCommand(ctx, command).Decode(&response)
	return response.ExecutionStats, err
}
