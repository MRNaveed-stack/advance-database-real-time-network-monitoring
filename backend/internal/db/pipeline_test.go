package db

import (
	"bytes"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestMetricRollupPipelinesAreValidAndIncludeMetricFamilies(t *testing.T) {
	for _, name := range []string{"rollup-hourly", "rollup-daily"} {
		pipeline, err := loadPipeline(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		if len(pipeline) < 4 {
			t.Fatalf("%s has only %d stages", name, len(pipeline))
		}
		foundMerge := false
		for _, stage := range pipeline {
			for _, element := range stage {
				if element.Key == "$merge" {
					foundMerge = true
				}
			}
		}
		if !foundMerge {
			t.Fatalf("%s has no materialized merge stage", name)
		}
	}
	daily, err := loadPipeline("rollup-daily")
	if err != nil {
		t.Fatal(err)
	}
	var encoded []byte
	for _, stage := range daily {
		part, marshalErr := bson.MarshalExtJSON(stage, false, false)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		encoded = append(encoded, part...)
	}
	for _, field := range []string{"cpuWeighted", "memoryWeighted", "diskWeighted", "bandwidthInWeighted", "latencyWeighted", "packetLossWeighted", "availabilityWeighted"} {
		if !bytes.Contains(encoded, []byte(field)) {
			t.Errorf("daily rollup lacks weighted average field %q", field)
		}
	}
}
