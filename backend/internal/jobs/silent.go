package jobs

import (
	"context"
	"errors"
	"log/slog"
	"rms/backend/internal/detect"
	"rms/backend/internal/store"
	"time"
)

func RunSilentDeviceChecker(ctx context.Context, db store.Store, pollInterval time.Duration, logger *slog.Logger) {
	if pollInterval <= 0 {
		pollInterval = 15 * time.Second
	}
	timer := time.NewTimer(pollInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			interval := pollInterval
			callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			settings, settingsErr := db.GetSettings(callCtx)
			if settingsErr == nil && settings.PollingIntervalSeconds > 0 {
				interval = time.Duration(settings.PollingIntervalSeconds) * time.Second
			} else if errors.Is(settingsErr, store.ErrNotFound) {
				interval = 15 * time.Second
			}
			changed, err := db.MarkSilent(callCtx, int(detect.SilenceTimeout(interval).Seconds()))
			cancel()
			if settingsErr != nil && !errors.Is(settingsErr, store.ErrNotFound) {
				logger.Warn("runtime settings read failed; using previous polling interval", "error", settingsErr)
			}
			if err != nil {
				logger.Error("silent device check failed", "error", err)
			} else if changed > 0 {
				logger.Info("silent devices marked down", "count", changed)
			}
			pollInterval = interval
			timer.Reset(interval)
		}
	}
}
