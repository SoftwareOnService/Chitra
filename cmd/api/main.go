package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/httpapi"
	"github.com/SoftwareOnService/Chitra/internal/platform/awsclient"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clients, err := awsclient.New(ctx, cfg)
	if err != nil {
		logger.Error("create AWS clients", "error", err)
		os.Exit(1)
	}
	authorizer, err := authz.NewSpiceDB(cfg.SpiceDBEndpoint, cfg.SpiceDBPresharedKey, cfg.SpiceDBPlaintext)
	if err != nil {
		logger.Error("create SpiceDB client", "error", err)
		os.Exit(1)
	}
	defer authorizer.Close()

	store := repository.NewDynamoStore(clients.DynamoDB, cfg.MetadataTable)
	objects := storage.NewS3Store(clients.S3, clients.S3Presign, cfg.MediaBucket, cfg.UploadURLTTL, cfg.DownloadURLTTL)
	api := httpapi.New(cfg, store, authorizer, objects, logger)

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	api.Register(e)

	startConfig := echo.StartConfig{
		Address:         cfg.HTTPAddr,
		GracefulTimeout: 10 * time.Second,
		OnShutdownError: func(err error) {
			logger.Error("graceful shutdown", "error", err)
		},
	}
	logger.Info("starting API", "address", cfg.HTTPAddr, "environment", cfg.Environment)
	if err := startConfig.Start(ctx, e); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("API stopped", "error", err)
		os.Exit(1)
	}
}
