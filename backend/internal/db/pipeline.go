package db

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

//go:embed pipelines/*.json
var pipelineFiles embed.FS

var scheduledPipelines = map[string]string{"rollup-hourly": "metrics", "rollup-daily": "metrics_rollup_1h", "archive-resolved": "incidents"}

func (m *Mongo) RunPipeline(ctx context.Context, name string) error {
	source, ok := scheduledPipelines[name]
	if !ok {
		return fmt.Errorf("pipeline %q is not scheduled", name)
	}
	pipeline, err := loadPipeline(name)
	if err != nil {
		return err
	}
	cur, err := m.database.Collection(source).Aggregate(ctx, pipeline)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
	}
	return cur.Err()
}

func loadPipeline(name string) (mongo.Pipeline, error) {
	raw, err := pipelineFiles.ReadFile("pipelines/" + name + ".json")
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var stages []json.RawMessage
	if err = json.Unmarshal(raw, &stages); err != nil {
		return nil, err
	}
	pipeline := mongo.Pipeline{}
	for index, stage := range stages {
		var doc bson.D
		if err = bson.UnmarshalExtJSON(stage, false, &doc); err != nil {
			return nil, fmt.Errorf("pipeline %s stage %d: %w", name, index, err)
		}
		pipeline = append(pipeline, doc)
	}
	return pipeline, nil
}
