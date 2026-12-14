package jobs

import (
	"context"
	"log/slog"
	"time"
)

type PipelineRunner interface {
	RunPipeline(context.Context, string) error
}

func RunPipelineScheduler(ctx context.Context, runner PipelineRunner, logger *slog.Logger) {
	types := []struct {
		name  string
		every time.Duration
	}{{"rollup-hourly", 5 * time.Minute}, {"rollup-daily", time.Hour}, {"archive-resolved", 24 * time.Hour}}
	for _, job := range types {
		job := job
		initialCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		if err := runner.RunPipeline(initialCtx, job.name); err != nil && ctx.Err() == nil {
			logger.Error("initial MongoDB pipeline run failed", "pipeline", job.name, "error", err)
		}
		cancel()
		go func() {
			ticker := time.NewTicker(job.every)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
					err := runner.RunPipeline(runCtx, job.name)
					cancel()
					if err != nil {
						logger.Error("scheduled MongoDB pipeline failed", "pipeline", job.name, "error", err)
					}
				}
			}
		}()
	}
}
