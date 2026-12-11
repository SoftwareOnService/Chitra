package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Environment string
	HTTPAddr    string

	AWSRegion          string
	AWSEndpoint        string
	AWSPresignEndpoint string
	MediaBucket        string
	MetadataTable  string
	ImageQueueURL  string
	VideoQueueURL  string
	S3UsePathStyle bool

	SpiceDBEndpoint     string
	SpiceDBPresharedKey string
	SpiceDBPlaintext    bool

	MetadataStreamARN        string
	AuthzSyncCheckpointTable string
	AuthzBackfillOnStartup   bool

	AuthMode string

	OIDCIssuer       string
	OIDCDiscoveryURL string
	OIDCAudience     string
	OIDCOrgClaim    string
	OIDCUserClaim   string
	OIDCHTTPTimeout time.Duration

	MaxJSONBodyBytes int64
	RateLimitRPS     int
	RateLimitBurst   int
	// TrustProxyHeaders enables reading the real client IP from Cloudflare's
	// CF-Connecting-IP header. Only enable when the API is reachable solely
	// through the Cloudflare Tunnel.
	TrustProxyHeaders bool

	UploadURLTTL   time.Duration
	DownloadURLTTL time.Duration
	MaxUploadBytes int64

	WorkerPollWaitSeconds   int32
	ImageConcurrency        int
	VideoConcurrency        int
	WorkerVisibilityGrace   time.Duration
	WorkerJobTimeout        time.Duration
	WorkerShutdownGrace     time.Duration
	WorkerReconcileInterval time.Duration
	FFmpegPath              string
	FFprobePath             string
	WatermarkPath           string
	WorkDir                 string
}

func Load() (Config, error) {
	cfg := Config{
		Environment:              getEnv("CHITRA_ENV", "local"),
		HTTPAddr:                 getEnv("CHITRA_HTTP_ADDR", ":8080"),
		AWSRegion:                getEnv("AWS_REGION", "us-east-1"),
		MediaBucket:              getEnv("CHITRA_MEDIA_BUCKET", "chitra-local-media-000000000000"),
		MetadataTable:            getEnv("CHITRA_METADATA_TABLE", "chitra-local-metadata"),
		ImageQueueURL:            getEnv("CHITRA_IMAGE_QUEUE_URL", "http://localhost:4566/000000000000/chitra-local-image-queue"),
		VideoQueueURL:            getEnv("CHITRA_VIDEO_QUEUE_URL", "http://localhost:4566/000000000000/chitra-local-video-queue"),
		S3UsePathStyle:           getBool("CHITRA_S3_PATH_STYLE", true),
		SpiceDBEndpoint:          getEnv("CHITRA_SPICEDB_ENDPOINT", "localhost:50051"),
		SpiceDBPresharedKey:      getEnv("CHITRA_SPICEDB_PRESHARED_KEY", "chitra-local-key"),
		SpiceDBPlaintext:         getBool("CHITRA_SPICEDB_PLAINTEXT", false),
		MetadataStreamARN:        getEnv("CHITRA_METADATA_STREAM_ARN", ""),
		AuthzSyncCheckpointTable: getEnv("CHITRA_AUTHZ_SYNC_CHECKPOINT_TABLE", "chitra-local-authz-sync-checkpoints"),
		AuthzBackfillOnStartup:   getBool("CHITRA_AUTHZ_BACKFILL_ON_STARTUP", true),
		AuthMode:                 getEnv("CHITRA_AUTH_MODE", "development-header"),
		OIDCIssuer:               getEnv("CHITRA_OIDC_ISSUER", ""),
		OIDCDiscoveryURL:         getEnv("CHITRA_OIDC_DISCOVERY_URL", ""),
		OIDCAudience:             getEnv("CHITRA_OIDC_AUDIENCE", ""),
		OIDCOrgClaim:             getEnv("CHITRA_OIDC_ORG_CLAIM", "urn:zitadel:iam:org:id"),
		OIDCUserClaim:            getEnv("CHITRA_OIDC_USER_CLAIM", "sub"),
		OIDCHTTPTimeout:          getDuration("CHITRA_OIDC_HTTP_TIMEOUT", 10*time.Second),
		MaxJSONBodyBytes:         getInt64("CHITRA_MAX_JSON_BODY_BYTES", 1<<20),
		RateLimitRPS:             int(getInt64("CHITRA_RATE_LIMIT_RPS", 20)),
		RateLimitBurst:           int(getInt64("CHITRA_RATE_LIMIT_BURST", 40)),
		TrustProxyHeaders:        getBool("CHITRA_TRUST_PROXY_HEADERS", false),
		UploadURLTTL:             getDuration("CHITRA_UPLOAD_URL_TTL", 15*time.Minute),
		DownloadURLTTL:           getDuration("CHITRA_DOWNLOAD_URL_TTL", 5*time.Minute),
		MaxUploadBytes:           getInt64("CHITRA_MAX_UPLOAD_BYTES", 5*1024*1024*1024*1024),
		WorkerPollWaitSeconds:    int32(getInt64("CHITRA_WORKER_POLL_WAIT_SECONDS", 20)),
		ImageConcurrency:         int(getInt64("CHITRA_IMAGE_CONCURRENCY", 4)),
		VideoConcurrency:         int(getInt64("CHITRA_VIDEO_CONCURRENCY", 1)),
		WorkerVisibilityGrace:    getDuration("CHITRA_WORKER_VISIBILITY_GRACE", 2*time.Minute),
		WorkerJobTimeout:         getDuration("CHITRA_WORKER_JOB_TIMEOUT", 2*time.Hour),
		WorkerShutdownGrace:      getDuration("CHITRA_WORKER_SHUTDOWN_GRACE", 2*time.Minute),
		WorkerReconcileInterval:  getDuration("CHITRA_WORKER_RECONCILE_INTERVAL", time.Minute),
		FFmpegPath:               getEnv("CHITRA_FFMPEG_PATH", "ffmpeg"),
		FFprobePath:              getEnv("CHITRA_FFPROBE_PATH", "ffprobe"),
		WatermarkPath:            getEnv("CHITRA_WATERMARK_PATH", "assets/watermark.png"),
		WorkDir:                  getEnv("CHITRA_WORK_DIR", os.TempDir()),
	}

	if cfg.Environment == "local" || cfg.Environment == "development" {
		cfg.AWSEndpoint = getEnv("AWS_ENDPOINT_URL", "http://localhost:4566")
		cfg.AWSPresignEndpoint = getEnv("CHITRA_S3_PRESIGN_ENDPOINT", "")
	}
	if cfg.Environment == "local" {
		cfg.SpiceDBPlaintext = getBool("CHITRA_SPICEDB_PLAINTEXT", true)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	var errs []error

	switch c.Environment {
	case "local", "development", "staging", "production":
	default:
		errs = append(errs, fmt.Errorf("unsupported CHITRA_ENV %q", c.Environment))
	}
	if c.HTTPAddr == "" {
		errs = append(errs, errors.New("CHITRA_HTTP_ADDR must not be empty"))
	}
	if c.AWSRegion == "" {
		errs = append(errs, errors.New("AWS_REGION must not be empty"))
	}
	if c.MediaBucket == "" {
		errs = append(errs, errors.New("CHITRA_MEDIA_BUCKET must not be empty"))
	}
	if c.MetadataTable == "" {
		errs = append(errs, errors.New("CHITRA_METADATA_TABLE must not be empty"))
	}
	if c.AuthzSyncCheckpointTable == "" {
		errs = append(errs, errors.New("CHITRA_AUTHZ_SYNC_CHECKPOINT_TABLE must not be empty"))
	}
	if c.SpiceDBEndpoint == "" {
		errs = append(errs, errors.New("CHITRA_SPICEDB_ENDPOINT must not be empty"))
	}
	if c.SpiceDBPresharedKey == "" {
		errs = append(errs, errors.New("CHITRA_SPICEDB_PRESHARED_KEY must not be empty"))
	}
	if c.UploadURLTTL <= 0 || c.UploadURLTTL > time.Hour {
		errs = append(errs, errors.New("CHITRA_UPLOAD_URL_TTL must be between 1s and 1h"))
	}
	if c.DownloadURLTTL <= 0 || c.DownloadURLTTL > time.Hour {
		errs = append(errs, errors.New("CHITRA_DOWNLOAD_URL_TTL must be between 1s and 1h"))
	}
	if c.MaxUploadBytes <= 0 || c.MaxUploadBytes > 5*1024*1024*1024*1024 {
		errs = append(errs, errors.New("CHITRA_MAX_UPLOAD_BYTES must be between 1 byte and 5 TiB"))
	}
	if c.MaxJSONBodyBytes <= 0 {
		errs = append(errs, errors.New("CHITRA_MAX_JSON_BODY_BYTES must be positive"))
	}
	if c.RateLimitRPS < 0 {
		errs = append(errs, errors.New("CHITRA_RATE_LIMIT_RPS must not be negative"))
	}
	if c.RateLimitBurst < 0 {
		errs = append(errs, errors.New("CHITRA_RATE_LIMIT_BURST must not be negative"))
	}
	if c.OIDCHTTPTimeout <= 0 {
		errs = append(errs, errors.New("CHITRA_OIDC_HTTP_TIMEOUT must be positive"))
	}
	if c.WorkerPollWaitSeconds < 0 || c.WorkerPollWaitSeconds > 20 {
		errs = append(errs, errors.New("CHITRA_WORKER_POLL_WAIT_SECONDS must be between 0 and 20"))
	}
	if c.WorkerVisibilityGrace <= 0 {
		errs = append(errs, errors.New("CHITRA_WORKER_VISIBILITY_GRACE must be positive"))
	}
	if c.WorkerJobTimeout <= 0 {
		errs = append(errs, errors.New("CHITRA_WORKER_JOB_TIMEOUT must be positive"))
	}
	if c.WorkerShutdownGrace <= 0 {
		errs = append(errs, errors.New("CHITRA_WORKER_SHUTDOWN_GRACE must be positive"))
	}
	if c.WorkerReconcileInterval <= 0 {
		errs = append(errs, errors.New("CHITRA_WORKER_RECONCILE_INTERVAL must be positive"))
	}
	// At least one concurrency must be positive (workers set only their type)
	if c.ImageConcurrency < 1 && c.VideoConcurrency < 1 {
		errs = append(errs, errors.New("at least one worker concurrency (CHITRA_IMAGE_CONCURRENCY or CHITRA_VIDEO_CONCURRENCY) must be positive"))
	}

	isLocal := c.Environment == "local" || c.Environment == "development"
	switch c.AuthMode {
	case "development-header":
		if !isLocal {
			errs = append(errs, errors.New("non-local environments require CHITRA_AUTH_MODE=oidc"))
		}
	case "oidc":
		if c.OIDCIssuer == "" {
			errs = append(errs, errors.New("CHITRA_OIDC_ISSUER is required when CHITRA_AUTH_MODE=oidc"))
		} else if u, err := url.Parse(c.OIDCIssuer); err != nil || u.Scheme != "https" {
			if !isLocal {
				errs = append(errs, errors.New("CHITRA_OIDC_ISSUER must be an https URL"))
			}
		}
		if c.OIDCDiscoveryURL != "" {
			if u, err := url.Parse(c.OIDCDiscoveryURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				errs = append(errs, errors.New("CHITRA_OIDC_DISCOVERY_URL must be a valid http or https URL"))
			} else if !isLocal && u.Scheme != "https" {
				errs = append(errs, errors.New("CHITRA_OIDC_DISCOVERY_URL must be an https URL"))
			}
		}
		if c.OIDCAudience == "" {
			errs = append(errs, errors.New("CHITRA_OIDC_AUDIENCE is required when CHITRA_AUTH_MODE=oidc"))
		}
		if strings.TrimSpace(c.OIDCOrgClaim) == "" {
			errs = append(errs, errors.New("CHITRA_OIDC_ORG_CLAIM must not be empty"))
		}
		if strings.TrimSpace(c.OIDCUserClaim) == "" {
			errs = append(errs, errors.New("CHITRA_OIDC_USER_CLAIM must not be empty"))
		}
	default:
		if isLocal {
			errs = append(errs, errors.New("local environments require CHITRA_AUTH_MODE=development-header or oidc"))
		} else {
			errs = append(errs, errors.New("non-local environments require CHITRA_AUTH_MODE=oidc"))
		}
	}

	if isLocal {
		if c.AWSEndpoint == "" {
			errs = append(errs, errors.New("local environments require AWS_ENDPOINT_URL"))
		} else if err := validateLocalEndpoint(c.AWSEndpoint); err != nil {
			errs = append(errs, err)
		}
		if c.AWSPresignEndpoint != "" {
			if err := validateLocalEndpoint(c.AWSPresignEndpoint); err != nil {
				errs = append(errs, err)
			}
		}
		if c.SpiceDBPresharedKey == "chitra-local-key" && c.Environment == "development" {
			errs = append(errs, errors.New("development must not use the default local SpiceDB key"))
		}
	} else {
		if c.SpiceDBPlaintext {
			errs = append(errs, errors.New("CHITRA_SPICEDB_PLAINTEXT must be false outside local environments"))
		}
		if c.SpiceDBPresharedKey == "chitra-local-key" {
			errs = append(errs, errors.New("the default local SpiceDB key is forbidden outside local environments"))
		}
		if c.AWSEndpoint != "" {
			if err := validateLocalEndpoint(c.AWSEndpoint); err == nil {
				errs = append(errs, errors.New("non-local environments must not use a loopback AWS endpoint"))
			}
		}
	}

	return errors.Join(errs...)
}

func validateLocalEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid AWS_ENDPOINT_URL: %w", err)
	}
	host := u.Hostname()
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("AWS_ENDPOINT_URL must use http or https")
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "localhost.floci.io", "floci", "host.docker.internal":
		return nil
	default:
		return fmt.Errorf("AWS_ENDPOINT_URL host %q is not an approved local emulator host", host)
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func getBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getInt64(key string, fallback int64) int64 {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getDuration(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func (c Config) IsLocal() bool {
	return c.Environment == "local" || c.Environment == "development"
}
