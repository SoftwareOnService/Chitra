package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var configEnvKeys = []string{
	"CHITRA_ENV",
	"CHITRA_HTTP_ADDR",
	"AWS_REGION",
	"AWS_ENDPOINT_URL",
	"CHITRA_MEDIA_BUCKET",
	"CHITRA_METADATA_TABLE",
	"CHITRA_IMAGE_QUEUE_URL",
	"CHITRA_VIDEO_QUEUE_URL",
	"CHITRA_S3_PATH_STYLE",
	"CHITRA_SPICEDB_ENDPOINT",
	"CHITRA_SPICEDB_PRESHARED_KEY",
	"CHITRA_SPICEDB_PLAINTEXT",
	"CHITRA_METADATA_STREAM_ARN",
	"CHITRA_AUTHZ_SYNC_CHECKPOINT_TABLE",
	"CHITRA_AUTH_MODE",
	"CHITRA_OIDC_ISSUER",
	"CHITRA_OIDC_AUDIENCE",
	"CHITRA_OIDC_ORG_CLAIM",
	"CHITRA_OIDC_USER_CLAIM",
	"CHITRA_OIDC_HTTP_TIMEOUT",
	"CHITRA_MAX_JSON_BODY_BYTES",
	"CHITRA_RATE_LIMIT_RPS",
	"CHITRA_RATE_LIMIT_BURST",
	"CHITRA_TRUST_PROXY_HEADERS",
	"CHITRA_UPLOAD_URL_TTL",
	"CHITRA_DOWNLOAD_URL_TTL",
	"CHITRA_MAX_UPLOAD_BYTES",
	"CHITRA_WORKER_POLL_WAIT_SECONDS",
	"CHITRA_IMAGE_CONCURRENCY",
	"CHITRA_VIDEO_CONCURRENCY",
	"CHITRA_WORKER_VISIBILITY_GRACE",
	"CHITRA_WORKER_JOB_TIMEOUT",
	"CHITRA_WORKER_SHUTDOWN_GRACE",
	"CHITRA_WORKER_RECONCILE_INTERVAL",
	"CHITRA_FFMPEG_PATH",
	"CHITRA_FFPROBE_PATH",
	"CHITRA_WATERMARK_PATH",
	"CHITRA_WORK_DIR",
}

// clearConfigEnv forces every setting back to its built-in fallback so the
// tests do not depend on the developer's shell or CI environment.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range configEnvKeys {
		t.Setenv(key, "")
	}
}

func validLocalConfig() Config {
	return Config{
		Environment:              "local",
		HTTPAddr:                 ":8080",
		AWSRegion:                "us-east-1",
		AWSEndpoint:              "http://localhost:4566",
		MediaBucket:              "bucket",
		MetadataTable:            "metadata",
		AuthzSyncCheckpointTable: "checkpoints",
		SpiceDBEndpoint:          "localhost:50051",
		SpiceDBPresharedKey:      "chitra-local-key",
		SpiceDBPlaintext:         true,
		AuthMode:                 "development-header",
		OIDCOrgClaim:             "urn:zitadel:iam:org:id",
		OIDCUserClaim:            "sub",
		OIDCHTTPTimeout:          10 * time.Second,
		MaxJSONBodyBytes:         1 << 20,
		RateLimitRPS:             0,
		RateLimitBurst:           0,
		TrustProxyHeaders:        false,
		UploadURLTTL:             15 * time.Minute,
		DownloadURLTTL:           5 * time.Minute,
		MaxUploadBytes:           1,
		ImageConcurrency:         1,
		VideoConcurrency:         1,
		WorkerVisibilityGrace:    2 * time.Minute,
		WorkerJobTimeout:         2 * time.Hour,
		WorkerShutdownGrace:      2 * time.Minute,
		WorkerReconcileInterval:  time.Minute,
	}
}

func validNonLocalConfig() Config {
	cfg := validLocalConfig()
	cfg.Environment = "production"
	cfg.AWSEndpoint = "https://s3.us-east-1.amazonaws.com"
	cfg.SpiceDBPresharedKey = "production-key"
	cfg.SpiceDBPlaintext = false
	cfg.AuthMode = "oidc"
	cfg.OIDCIssuer = "https://zitadel.example.com"
	cfg.OIDCAudience = "chitra-api"
	return cfg
}

func TestLoadLocalDefaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "local", cfg.Environment)
	assert.Equal(t, ":8080", cfg.HTTPAddr)
	assert.Equal(t, "us-east-1", cfg.AWSRegion)
	assert.Equal(t, "http://localhost:4566", cfg.AWSEndpoint)
	assert.Equal(t, "chitra-local-media-000000000000", cfg.MediaBucket)
	assert.Equal(t, "chitra-local-metadata", cfg.MetadataTable)
	assert.Equal(t, "http://localhost:4566/000000000000/chitra-local-image-queue", cfg.ImageQueueURL)
	assert.Equal(t, "http://localhost:4566/000000000000/chitra-local-video-queue", cfg.VideoQueueURL)
	assert.True(t, cfg.S3UsePathStyle)
	assert.Equal(t, "localhost:50051", cfg.SpiceDBEndpoint)
	assert.Equal(t, "chitra-local-key", cfg.SpiceDBPresharedKey)
	assert.True(t, cfg.SpiceDBPlaintext)
	assert.Empty(t, cfg.MetadataStreamARN)
	assert.Equal(t, "chitra-local-authz-sync-checkpoints", cfg.AuthzSyncCheckpointTable)
	assert.Equal(t, "development-header", cfg.AuthMode)
	assert.Empty(t, cfg.OIDCIssuer)
	assert.Empty(t, cfg.OIDCAudience)
	assert.Equal(t, "urn:zitadel:iam:org:id", cfg.OIDCOrgClaim)
	assert.Equal(t, "sub", cfg.OIDCUserClaim)
	assert.Equal(t, 10*time.Second, cfg.OIDCHTTPTimeout)
	assert.Equal(t, int64(1<<20), cfg.MaxJSONBodyBytes)
	assert.Equal(t, 20, cfg.RateLimitRPS)
	assert.Equal(t, 40, cfg.RateLimitBurst)
	assert.False(t, cfg.TrustProxyHeaders)
	assert.Equal(t, 15*time.Minute, cfg.UploadURLTTL)
	assert.Equal(t, 5*time.Minute, cfg.DownloadURLTTL)
	assert.Equal(t, int64(5)*1024*1024*1024*1024, cfg.MaxUploadBytes)
	assert.Equal(t, int32(20), cfg.WorkerPollWaitSeconds)
	assert.Equal(t, 4, cfg.ImageConcurrency)
	assert.Equal(t, 1, cfg.VideoConcurrency)
	assert.Equal(t, 2*time.Minute, cfg.WorkerVisibilityGrace)
	assert.Equal(t, 2*time.Hour, cfg.WorkerJobTimeout)
	assert.Equal(t, 2*time.Minute, cfg.WorkerShutdownGrace)
	assert.Equal(t, time.Minute, cfg.WorkerReconcileInterval)
	assert.Equal(t, "ffmpeg", cfg.FFmpegPath)
	assert.Equal(t, "ffprobe", cfg.FFprobePath)
	assert.Equal(t, "assets/watermark.png", cfg.WatermarkPath)
	assert.Equal(t, os.TempDir(), cfg.WorkDir)
	assert.True(t, cfg.IsLocal())
	assert.NoError(t, cfg.Validate())
}

func TestLoadEnvironmentOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("CHITRA_ENV", "local")
	t.Setenv("CHITRA_HTTP_ADDR", ":9090")
	t.Setenv("AWS_REGION", "eu-west-1")
	t.Setenv("AWS_ENDPOINT_URL", "http://127.0.0.1:4566")
	t.Setenv("CHITRA_SPICEDB_PRESHARED_KEY", "dev-key")
	t.Setenv("CHITRA_SPICEDB_PLAINTEXT", "true")
	t.Setenv("CHITRA_AUTH_MODE", "development-header")
	t.Setenv("CHITRA_UPLOAD_URL_TTL", "1m")
	t.Setenv("CHITRA_DOWNLOAD_URL_TTL", "2m")
	t.Setenv("CHITRA_MAX_UPLOAD_BYTES", "12345")
	t.Setenv("CHITRA_S3_PATH_STYLE", "false")
	t.Setenv("CHITRA_IMAGE_CONCURRENCY", "2")
	t.Setenv("CHITRA_VIDEO_CONCURRENCY", "3")
	t.Setenv("CHITRA_WORKER_POLL_WAIT_SECONDS", "7")
	t.Setenv("CHITRA_WORK_DIR", "work")

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "local", cfg.Environment)
	assert.Equal(t, ":9090", cfg.HTTPAddr)
	assert.Equal(t, "eu-west-1", cfg.AWSRegion)
	assert.Equal(t, "http://127.0.0.1:4566", cfg.AWSEndpoint)
	assert.Equal(t, "dev-key", cfg.SpiceDBPresharedKey)
	assert.True(t, cfg.SpiceDBPlaintext)
	assert.Equal(t, time.Minute, cfg.UploadURLTTL)
	assert.Equal(t, 2*time.Minute, cfg.DownloadURLTTL)
	assert.Equal(t, int64(12345), cfg.MaxUploadBytes)
	assert.False(t, cfg.S3UsePathStyle)
	assert.Equal(t, 2, cfg.ImageConcurrency)
	assert.Equal(t, 3, cfg.VideoConcurrency)
	assert.Equal(t, int32(7), cfg.WorkerPollWaitSeconds)
	assert.Equal(t, "work", cfg.WorkDir)
	assert.True(t, cfg.IsLocal())
}

func TestValidateLocalConfig(t *testing.T) {
	assert.NoError(t, validLocalConfig().Validate())
}

func TestValidateLocalAuthModes(t *testing.T) {
	for _, environment := range []string{"local", "development"} {
		t.Run(environment+"/development-header", func(t *testing.T) {
			cfg := validLocalConfig()
			cfg.Environment = environment
			if environment == "development" {
				cfg.SpiceDBPresharedKey = "dev-key"
			}
			assert.NoError(t, cfg.Validate())
		})
		t.Run(environment+"/oidc", func(t *testing.T) {
			cfg := validLocalConfig()
			cfg.Environment = environment
			cfg.AuthMode = "oidc"
			cfg.OIDCIssuer = "http://localhost:8081"
			cfg.OIDCAudience = "chitra-api"
			if environment == "development" {
				cfg.SpiceDBPresharedKey = "dev-key"
			}
			assert.NoError(t, cfg.Validate())
		})
		t.Run(environment+"/unknown", func(t *testing.T) {
			cfg := validLocalConfig()
			cfg.Environment = environment
			cfg.AuthMode = "basic"
			if environment == "development" {
				cfg.SpiceDBPresharedKey = "dev-key"
			}
			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, "local environments require CHITRA_AUTH_MODE=development-header or oidc")
		})
	}
}

func TestValidateNonLocalRequiresOIDC(t *testing.T) {
	for _, environment := range []string{"staging", "production"} {
		t.Run(environment+"/development-header", func(t *testing.T) {
			cfg := validNonLocalConfig()
			cfg.Environment = environment
			cfg.AuthMode = "development-header"

			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, "non-local environments require CHITRA_AUTH_MODE=oidc")
		})
		t.Run(environment+"/oidc", func(t *testing.T) {
			cfg := validNonLocalConfig()
			cfg.Environment = environment
			assert.NoError(t, cfg.Validate())
		})
	}
}

func TestValidateOIDCRequiredFields(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		message string
	}{
		{
			name:    "issuer required",
			mutate:  func(c *Config) { c.OIDCIssuer = "" },
			message: "CHITRA_OIDC_ISSUER is required when CHITRA_AUTH_MODE=oidc",
		},
		{
			name:    "audience required",
			mutate:  func(c *Config) { c.OIDCAudience = "" },
			message: "CHITRA_OIDC_AUDIENCE is required when CHITRA_AUTH_MODE=oidc",
		},
		{
			name:    "issuer must be https",
			mutate:  func(c *Config) { c.OIDCIssuer = "http://zitadel.example.com" },
			message: "CHITRA_OIDC_ISSUER must be an https URL",
		},
		{
			name:    "issuer must parse",
			mutate:  func(c *Config) { c.OIDCIssuer = "://bad" },
			message: "CHITRA_OIDC_ISSUER must be an https URL",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validNonLocalConfig()
			tt.mutate(&cfg)
			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}

func TestLoadOIDCEnvironmentOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("CHITRA_AUTH_MODE", "oidc")
	t.Setenv("CHITRA_OIDC_ISSUER", "https://zitadel.example.com")
	t.Setenv("CHITRA_OIDC_AUDIENCE", "chitra-api")
	t.Setenv("CHITRA_OIDC_ORG_CLAIM", "org_id")
	t.Setenv("CHITRA_OIDC_USER_CLAIM", "email")
	t.Setenv("CHITRA_OIDC_HTTP_TIMEOUT", "3s")
	t.Setenv("CHITRA_MAX_JSON_BODY_BYTES", "2048")
	t.Setenv("CHITRA_RATE_LIMIT_RPS", "5")
	t.Setenv("CHITRA_RATE_LIMIT_BURST", "9")
	t.Setenv("CHITRA_TRUST_PROXY_HEADERS", "true")

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "oidc", cfg.AuthMode)
	assert.Equal(t, "https://zitadel.example.com", cfg.OIDCIssuer)
	assert.Equal(t, "chitra-api", cfg.OIDCAudience)
	assert.Equal(t, "org_id", cfg.OIDCOrgClaim)
	assert.Equal(t, "email", cfg.OIDCUserClaim)
	assert.Equal(t, 3*time.Second, cfg.OIDCHTTPTimeout)
	assert.Equal(t, int64(2048), cfg.MaxJSONBodyBytes)
	assert.Equal(t, 5, cfg.RateLimitRPS)
	assert.Equal(t, 9, cfg.RateLimitBurst)
	assert.True(t, cfg.TrustProxyHeaders)
}

func TestValidateRejectsPlaintextOutsideLocalEnvironments(t *testing.T) {
	cfg := validNonLocalConfig()
	cfg.SpiceDBPlaintext = true

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, "CHITRA_SPICEDB_PLAINTEXT must be false outside local environments")
}

func TestValidateRejectsDefaultKeyOutsideLocalEnvironments(t *testing.T) {
	cfg := validNonLocalConfig()
	cfg.SpiceDBPresharedKey = "chitra-local-key"

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, "the default local SpiceDB key is forbidden outside local environments")
}

func TestValidateRejectsLoopbackEndpointOutsideLocalEnvironments(t *testing.T) {
	for _, endpoint := range []string{
		"http://localhost:4566",
		"http://127.0.0.1:4566",
		"http://[::1]:4566",
		"http://floci:4566",
	} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := validNonLocalConfig()
			cfg.AWSEndpoint = endpoint

			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, "non-local environments must not use a loopback AWS endpoint")
		})
	}
}

func TestValidateRejectsDefaultKeyInDevelopment(t *testing.T) {
	cfg := validLocalConfig()
	cfg.Environment = "development"

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, "development must not use the default local SpiceDB key")
}

func TestValidateRequiresLocalEndpoint(t *testing.T) {
	cfg := validLocalConfig()
	cfg.AWSEndpoint = ""

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, "local environments require AWS_ENDPOINT_URL")
}

func TestValidateRejectsUnapprovedLocalEndpoint(t *testing.T) {
	cfg := validLocalConfig()
	cfg.AWSEndpoint = "http://example.com:4566"

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, `AWS_ENDPOINT_URL host "example.com" is not an approved local emulator host`)
}

func TestValidateRejectsUnsupportedEnvironment(t *testing.T) {
	cfg := validLocalConfig()
	cfg.Environment = "qa"

	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorContains(t, err, `unsupported CHITRA_ENV "qa"`)
}

func TestValidateRequiredFields(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		message string
	}{
		{name: "http addr", mutate: func(c *Config) { c.HTTPAddr = "" }, message: "CHITRA_HTTP_ADDR must not be empty"},
		{name: "region", mutate: func(c *Config) { c.AWSRegion = "" }, message: "AWS_REGION must not be empty"},
		{name: "bucket", mutate: func(c *Config) { c.MediaBucket = "" }, message: "CHITRA_MEDIA_BUCKET must not be empty"},
		{name: "metadata table", mutate: func(c *Config) { c.MetadataTable = "" }, message: "CHITRA_METADATA_TABLE must not be empty"},
		{name: "spicedb endpoint", mutate: func(c *Config) { c.SpiceDBEndpoint = "" }, message: "CHITRA_SPICEDB_ENDPOINT must not be empty"},
		{name: "spicedb key", mutate: func(c *Config) { c.SpiceDBPresharedKey = "" }, message: "CHITRA_SPICEDB_PRESHARED_KEY must not be empty"},
		{name: "upload ttl", mutate: func(c *Config) { c.UploadURLTTL = 0 }, message: "CHITRA_UPLOAD_URL_TTL must be between 1s and 1h"},
		{name: "download ttl", mutate: func(c *Config) { c.DownloadURLTTL = 0 }, message: "CHITRA_DOWNLOAD_URL_TTL must be between 1s and 1h"},
		{name: "upload ttl too long", mutate: func(c *Config) { c.UploadURLTTL = 2 * time.Hour }, message: "CHITRA_UPLOAD_URL_TTL must be between 1s and 1h"},
		{name: "max upload", mutate: func(c *Config) { c.MaxUploadBytes = 0 }, message: "CHITRA_MAX_UPLOAD_BYTES must be between 1 byte and 5 TiB"},
		{name: "max json body", mutate: func(c *Config) { c.MaxJSONBodyBytes = 0 }, message: "CHITRA_MAX_JSON_BODY_BYTES must be positive"},
		{name: "negative rate limit", mutate: func(c *Config) { c.RateLimitRPS = -1 }, message: "CHITRA_RATE_LIMIT_RPS must not be negative"},
		{name: "negative burst", mutate: func(c *Config) { c.RateLimitBurst = -1 }, message: "CHITRA_RATE_LIMIT_BURST must not be negative"},
		{name: "image concurrency", mutate: func(c *Config) { c.ImageConcurrency = 0 }, message: "worker concurrency must be positive"},
		{name: "video concurrency", mutate: func(c *Config) { c.VideoConcurrency = 0 }, message: "worker concurrency must be positive"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validLocalConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}
