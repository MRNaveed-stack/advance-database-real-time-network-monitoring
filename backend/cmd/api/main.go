package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rms/backend/internal/auth"
	"rms/backend/internal/config"
	"rms/backend/internal/db"
	"rms/backend/internal/detect"
	"rms/backend/internal/httpapi"
	"rms/backend/internal/jobs"
	"rms/backend/internal/sse"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration invalid", "error", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	mongo, err := db.Connect(connectCtx, cfg.MongoURI, cfg.MongoDatabase)
	cancel()
	if err != nil {
		logger.Error("MongoDB connection failed; check the SSM-backed connection settings")
		os.Exit(1)
	}
	settingsCtx, settingsCancel := context.WithTimeout(ctx, 3*time.Second)
	settings, settingsErr := mongo.GetSettings(settingsCtx)
	settingsCancel()
	if settingsErr == nil {
		cfg.Thresholds = settings.Thresholds
		cfg.ConsecutiveBreaches = settings.ConsecutiveBreaches
		cfg.PollingInterval = time.Duration(settings.PollingIntervalSeconds) * time.Second
	} else {
		logger.Warn("runtime settings unavailable; using configured defaults", "error", settingsErr)
	}
	defer func() {
		closeCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		if e := mongo.Close(closeCtx); e != nil {
			logger.Error("MongoDB disconnect failed", "error", e)
		}
	}()
	hub := sse.NewHub()
	tokenService := auth.New(cfg.JWTSecret, 15*time.Minute)
	evaluator := detect.New(cfg.Thresholds, cfg.ConsecutiveBreaches)
	handler := httpapi.New(mongo, evaluator, tokenService, logger, hub, cfg.DeviceTokens, cfg.SimulatedDeviceIDs, cfg.AllowedOrigin, cfg.BodyLimit)
	go jobs.RunSilentDeviceChecker(ctx, mongo, cfg.PollingInterval, logger)
	go jobs.RunPipelineScheduler(ctx, mongo, logger)
	for _, collection := range []string{"events", "incidents", "devices"} {
		collection := collection
		go watchCollection(ctx, mongo, hub, logger, collection)
	}
	server := &http.Server{Addr: cfg.ListenAddr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	go func() {
		<-ctx.Done()
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("HTTP shutdown failed", "error", err)
		}
	}()
	logger.Info("RMS API listening", "address", cfg.ListenAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
}

func watchCollection(ctx context.Context, m *db.Mongo, hub *sse.Hub, logger *slog.Logger, collection string) {
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.WatchCollection(ctx, collection, func(id string, payload []byte) {
			hub.Publish(sse.Event{ID: id, Type: collection[:len(collection)-1], Data: payload})
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logger.Warn("MongoDB Change Stream stopped; retrying", "collection", collection, "error", err)
		}
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
