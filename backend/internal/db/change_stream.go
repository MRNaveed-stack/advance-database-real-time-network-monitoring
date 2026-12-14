package db

import (
	"context"
	"encoding/json"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"time"
)

// WatchCollection resumes from that collection's persisted token and saves each
// new token after publishing. Call once for events, incidents, and devices.
func (m *Mongo) WatchCollection(ctx context.Context, collection string, publish func(string, []byte)) error {
	var resume bson.Raw
	stateErr := m.database.Collection("stream_state").FindOne(ctx, bson.D{{Key: "streamName", Value: collection}}).Decode(&resume)
	if stateErr != nil && !errors.Is(stateErr, mongo.ErrNoDocuments) {
		return stateErr
	}
	watchOptions := options.ChangeStream().SetFullDocument(options.UpdateLookup)
	if len(resume) > 0 {
		token := resume.Lookup("resumeToken")
		if token.Type == bson.TypeEmbeddedDocument {
			watchOptions.SetResumeAfter(token.Document())
		}
	}
	stream, err := m.database.Collection(collection).Watch(ctx, mongo.Pipeline{}, watchOptions)
	if err != nil {
		return err
	}
	defer stream.Close(ctx)
	for stream.Next(ctx) {
		var change struct {
			FullDocument bson.Raw `bson:"fullDocument"`
		}
		if err := stream.Decode(&change); err != nil {
			return err
		}
		if len(change.FullDocument) > 0 {
			var document map[string]any
			if err := bson.Unmarshal(change.FullDocument, &document); err != nil {
				return err
			}
			raw, err := json.Marshal(document)
			if err != nil {
				return err
			}
			publish(documentID(collection, document), raw)
		}
		_, err = m.database.Collection("stream_state").UpdateOne(ctx, bson.D{{Key: "streamName", Value: collection}}, bson.D{{Key: "$set", Value: bson.D{{Key: "resumeToken", Value: stream.ResumeToken()}, {Key: "updatedAt", Value: time.Now().UTC()}, {Key: "schemaVersion", Value: 1}}}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return err
		}
	}
	if err := stream.Err(); err != nil {
		return err
	}
	return ctx.Err()
}

func documentID(collection string, document map[string]any) string {
	key := map[string]string{"events": "eventId", "incidents": "incidentId", "devices": "deviceId"}[collection]
	if id, ok := document[key].(string); ok {
		return id
	}
	return ""
}
