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

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/SoftwareOnService/Chitra/internal/authn"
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

	var verifier authn.TokenVerifier
	if cfg.AuthMode == "oidc" {
		v, err := authn.NewOIDCVerifierWithRetry(
			ctx,
			cfg.OIDCIssuer,
			cfg.OIDCDiscoveryURL,
			cfg.OIDCAudience,
			cfg.OIDCOrgClaim,
			cfg.OIDCUserClaim,
			cfg.OIDCHTTPTimeout,
			10,              // max retries
			3*time.Second,   // base delay
		)
		if err != nil {
			logger.Error("create OIDC verifier", "error", err)
			os.Exit(1)
		}
		verifier = v
		logger.Info("OIDC authentication enabled", "issuer", cfg.OIDCIssuer, "audience", cfg.OIDCAudience)
	}

	api := httpapi.New(cfg, store, authorizer, objects, verifier, logger)

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	e.Use(httpapi.SecurityHeaders(cfg.IsLocal()))
	e.Use(httpapi.RateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst, cfg.TrustProxyHeaders))
	e.Use(httpapi.BodyLimit(cfg.MaxJSONBodyBytes))
	api.Register(e)

	startConfig := echo.StartConfig{
		Address:         cfg.HTTPAddr,
		GracefulTimeout: 10 * time.Second,
		OnShutdownError: func(err error) {
			logger.Error("graceful shutdown", "error", err)
		},
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			s.ReadTimeout = 30 * time.Second
			s.WriteTimeout = 60 * time.Second
			s.IdleTimeout = 2 * time.Minute
			s.MaxHeaderBytes = 1 << 20
			return nil
		},
	}
	logger.Info("starting API", "address", cfg.HTTPAddr, "environment", cfg.Environment)
	if err := startConfig.Start(ctx, e); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("API stopped", "error", err)
		os.Exit(1)
	}
}
