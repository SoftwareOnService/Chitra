# Chitra — Security Audit & Authentication/Authorization Implementation

**Date:** 2026-12-09  
**Scope:** `internal/`, `cmd/`, `infra/terraform/`, `web/`, `compose.yaml`, `authz/schema.zed`  
**Auditor:** OpenCode (automated review + manual code tracing)  
**Status:** Findings are current as of the repository state reviewed. Code in this document is a reference implementation; adapt names/versions to your deployment.

---

## 1. Executive summary

Chitra has a **real, well-designed authorization layer** (SpiceDB, org-scoped object IDs, fully consistent checks, fail-closed sync gates) sitting behind a **placeholder authentication layer** that trusts two request headers.

The net effect today:

- Anyone who can reach the API can claim any organization and any user.
- The default local identity (`local-org` / `local-user`) and the default root folder ULID are published in the README.
- Because authorization is derived from the spoofed principal, the SpiceDB layer can be bypassed entirely by changing a header.

The code currently refuses to start outside `local`/`development` (`internal/config/config.go:168-169`). **That guard is the only thing preventing full compromise.** It must stay in place until the OIDC implementation in this document is complete and tested.

### Risk summary

| ID | Severity | Finding | Live today? |
|----|----------|---------|-------------|
| S-01 | **Critical** | No authentication; spoofable identity headers | Yes, if the API is reachable |
| S-02 | **High** | Tenant ID is client-controlled | Yes |
| S-03 | **Medium** | Unbounded request bodies + no server timeouts | Yes |
| S-04 | **Medium** | FFmpeg processes untrusted uploads without sandboxing | Yes |
| S-05 | **Medium** | SpiceDB exposed on all interfaces with default key | Yes (compose setup) |
| S-06 | **Medium** | Originals served before content validation | Yes |
| S-07 | Medium | No rate limits or upload quotas | Yes |
| S-08 | Low | S3 lacks explicit SSE, versioning, TLS-only policy | Production gap |
| S-09 | Low | Missing security headers; broad S3 CORS | Yes |
| S-10 | Low | No tests for authentication/authorization middleware | Yes |
| S-11 | Info | `changePermission` accepts arbitrary subject IDs | Design note |
| S-12 | Info | Video previews are not watermarked | Product decision |

### Recommended target architecture

```
Browser (SPA)
   │  Authorization: Bearer <JWT>   (Authorization Code + PKCE)
   ▼
Chitra API (Go, Echo v5)
   │  1. Verify JWT (issuer, audience, exp, nbf, signature via JWKS)
   │  2. Principal{OrgID, UserID} from verified claims
   │  3. SpiceDB CheckPermission (fully consistent)
   ▼
SpiceDB  ←── DynamoDB Streams authz-sync
   ▲
   └── relationships (folder/asset/team)

IdP: Zitadel (OIDC)  ── issues JWTs with org + user claims
Workers/authz-sync   ── client-credentials / workload identity
```

**Key principle:** the IdP answers *who you are* and *which org you belong to*. SpiceDB answers *what you can do*. Do not move fine-grained folder/asset permissions into the IdP.

---

## 2. Architecture and trust boundaries

| Boundary | Trusted input | Untrusted input | Current handling |
|----------|---------------|-----------------|------------------|
| HTTP → API | Server config, SpiceDB responses | Headers, JSON bodies, path params, query strings | Header identity trusted (S-01); bodies unbounded (S-03) |
| API → S3 | Presigned URLs, server-built keys | Object bytes uploaded by clients | Size/content-type signed; magic bytes checked later (S-06) |
| S3 event → worker | EventBridge/SQS messages | Object contents | Bucket + key validated; media validated before FFmpeg |
| DynamoDB Stream → authz-sync | Stream records | Record payloads | Org-scoped reconciliation; fail-closed |
| Browser → S3 | Presigned URL | Uploaded bytes | Short TTL; bucket public access blocked |
| Compose network | Loopback services | Anyone on the host network | SpiceDB on `0.0.0.0` with known key (S-05) |

---

## 3. Findings

### S-01 — No authentication; identity is a spoofable header (Critical)

**Location:** `internal/httpapi/auth.go:24-41`, `internal/config/config.go:68`, `web/src/lib/api.ts:62-63,80-81`

**Evidence:**

```go
orgID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-Org-ID"))
userID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-User-ID"))
if !identityID.MatchString(orgID) || !identityID.MatchString(userID) {
    return echo.NewHTTPError(http.StatusUnauthorized, "...")
}
principal := Principal{OrgID: orgID, UserID: userID}
```

There is no token, signature, session, or credential. The frontend sends static values from build-time env:

```ts
const ORG_ID = import.meta.env.VITE_CHITRA_ORG_ID ?? 'local-org'
const USER_ID = import.meta.env.VITE_CHITRA_USER_ID ?? 'local-user'
headers.set('X-Chitra-Org-ID', ORG_ID)
headers.set('X-Chitra-User-ID', USER_ID)
```

**Impact:** Full impersonation. An attacker can claim an editor user in any org, list folders, download originals, move assets, and grant permissions. The README publishes the default root folder ID, so the default local setup is trivially fully accessible.

**Mitigation in place:** non-local startup is rejected (`config.go:168-169`). Keep this guard until OIDC is implemented.

**Remediation:** implement OIDC/JWT verification (Section 4), derive `Principal` from verified claims, and keep `development-header` only for local with an explicit opt-in.

---

### S-02 — Tenant boundary is client-controlled (High)

**Location:** `internal/domain/model.go:137-149`, `internal/repository/dynamodb.go:55-76,194-215`, `internal/httpapi/server.go:77-124`

All DynamoDB keys are built from `principal.OrgID`:

```go
func FolderKey(orgID, folderID string) map[string]string {
    return map[string]string{
        "PK": fmt.Sprintf("ORG#%s#FOLDER#%s", orgID, folderID),
        "SK": "METADATA",
    }
}
```

If `OrgID` still comes from `X-Chitra-Org-ID` after authentication is added, a valid user in org A can read org B by changing the header. SpiceDB's org-scoped IDs (`orgID + "/" + resourceID`) do not help when the attacker chooses the org.

**Remediation:** derive `OrgID` from the verified token. If multi-org users must select an org, treat the selection as a *request* and validate it against the token's org memberships. Never accept a client-supplied org as authority.

---

### S-03 — Unbounded request bodies and no server timeouts (Medium)

**Location:** `internal/httpapi/handlers.go:56,134,239,362,396` (`echo.BindBody`), `cmd/api/main.go:50-61`

Echo reads the entire JSON body into memory. There is no `BodyLimit` middleware, no `http.MaxBytesReader`, and no `ReadHeaderTimeout`/`ReadTimeout`/`IdleTimeout`. Only `RequestLogger` and `Recover` are installed.

**Impact:** A single large JSON body or a Slowloris-style connection set can exhaust memory or connections. Since identity is just a header, an unauthenticated attacker can reach the handlers.

**Remediation:** add a body limit and server timeouts (Section 6.1).

---

### S-04 — FFmpeg processes untrusted uploads without sandboxing (Medium)

**Location:** `internal/media/processor.go:172-186`, `internal/worker/worker.go:301-347`

`ffmpeg`/`ffprobe` run on user-uploaded files with the worker's privileges and network access. `mimetype` validates only the container signature. FFmpeg's demuxers/decoders are a large attack surface; crafted media can trigger decoder CVEs, resource exhaustion, or (depending on format and protocol configuration) external references.

**Impact:** Potential RCE, local file read, SSRF, or memory/CPU exhaustion via a malicious upload.

**Remediation:** sandbox the media pipeline (no network, read-only FS, non-root, seccomp, CPU/memory/time limits), add `-protocol_whitelist file,pipe`, force the demuxer from the detected type, and keep FFmpeg patched. See Section 6.2.

---

### S-05 — SpiceDB exposed on all interfaces with the default key (Medium)

**Location:** `compose.yaml:9-20`

```yaml
ports:
  - "50051:50051"
  - "9090:9090"
command:
  - --grpc-preshared-key
  - chitra-local-key
```

The README's `docker run` uses `127.0.0.1:50051:50051`, but compose publishes on all interfaces and hardcodes the key.

**Impact:** On a shared dev machine/network, anyone can talk to SpiceDB with the known key and write authorization relationships — a direct authorization bypass in the dev environment.

**Remediation:** bind to loopback, load the key from an environment variable/secret, and drop the metrics port unless needed. See Section 6.4.

---

### S-06 — Originals are served before content validation (Medium)

**Location:** `internal/httpapi/handlers.go:253-266` (`completeUpload`), `handlers.go:325-335` (`getAssetURL` original)

`completeUpload` marks the upload complete after `VerifyObject` checks only size and Content-Type from S3 HEAD. Magic-byte validation happens later in the worker (`media.Validate`). The original download path checks `Head` but does **not** require `asset.Status == READY`.

**Impact:** Authorized users can download unvalidated bytes before the worker rejects them. Content-Type is allowlisted to image/video (so this is not stored XSS), but it bypasses the intended "validate before serving" control and can distribute malware to collaborators.

**Remediation:** validate magic bytes synchronously before `MarkUploadCompleted`, or require `AssetReady`/`ValidatedAt` before presigning originals. See Section 6.2.

---

### S-07 — No rate limits or upload quotas (Medium)

`initUpload` creates a DynamoDB row and (for large files) a multipart upload per call. `getAssetURL` issues presigned URLs. `changePermission` writes to SpiceDB. None are rate-limited.

**Impact:** Cost/DoS, metadata flooding, SpiceDB write amplification, and abuse of the 5 TiB `CHITRA_MAX_UPLOAD_BYTES` default.

**Remediation:** per-principal rate limits, per-org upload quotas, and a lower default maximum upload size. Prefer edge/gateway limits plus an application-level limiter for expensive endpoints.

---

### S-08 — S3 lacks explicit SSE, versioning, and TLS-only policy (Low, production gap)

`infra/terraform/s3.tf` has public-access blocking and CORS, but no `aws_s3_bucket_server_side_encryption_configuration`, no versioning, no access logging, and no bucket policy denying non-TLS requests. SQS already has `sqs_managed_sse_enabled = true` (`queues.tf`).

**Remediation:** add SSE-KMS (or SSE-S3), versioning, access logging, and a `Deny` policy for `aws:SecureTransport=false`. See Section 6.3.

---

### S-09 — Missing security headers; broad S3 CORS (Low)

The API installs only `RequestLogger` and `Recover` (`cmd/api/main.go:50-53`). There is no CSP, HSTS, `X-Content-Type-Options`, `X-Frame-Options`, or `Referrer-Policy`. S3 CORS allows `allowed_headers = ["*"]` (`s3.tf:18`).

**Remediation:** add `middleware.Secure()` (or edge headers) and narrow CORS to the headers actually used (`content-type`, `x-amz-*`).

---

### S-10 — No tests for authentication/authorization middleware (Low)

`internal/httpapi/handlers_test.go` covers `mapError` and validation helpers, but there are no tests for `Authentication`, `authorizeFolder`, `authorizeAsset`, or `changePermission`. Add table-driven tests with a fake `authz.Authorizer` and a fake token verifier. See Sections 4.8 and 5.7.

---

### S-11 — `changePermission` accepts arbitrary subject IDs (Info)

`changePermission` validates `resource_id` as a ULID but does not validate `subject_id` against an org directory. It relies on `authz.WriteRelationship`, which checks the format via `safeID` and scopes the subject to the org.

**Impact:** An editor can pre-grant access to a non-existent user ID. This is not cross-tenant (the subject is org-scoped), but it can create dangling grants and confusing audit trails.

**Remediation:** if you add a user directory (Zitadel), verify the subject exists in the org before writing the relationship.

---

### S-12 — Video previews are not watermarked (Info / product decision)

`ProcessImage` overlays a watermark (`processor.go:117-140`). `ProcessVideo` produces a 720p H.264 preview with no watermark (`processor.go:142-170`). A `view_preview` grant therefore yields an unwatermarked 720p copy.

**Remediation:** if watermarking is a product requirement for video, add an overlay filter or a separate "preview" variant; otherwise document that video previews are intentionally clean.

---

## 4. Authentication implementation

### 4.1 Target design

- **IdP:** Zitadel (self-hosted OIDC). Alternatives: Keycloak, Authentik, Ory, WorkOS/Auth0.
- **Go verifier:** `github.com/coreos/go-oidc/v3/oidc` + `golang.org/x/oauth2`.
- **Flow:** SPA uses Authorization Code + PKCE; API validates the access token as a JWT.
- **Principal:** `OrgID` from a verified claim (Zitadel `urn:zitadel:iam:org:id`), `UserID` from `sub`.
- **No client-supplied org authority.** `X-Chitra-Org-ID` is removed from the trust path.
- **Dev mode:** `development-header` remains available only when `CHITRA_ENV=local` (or `development`).

> **Zitadel note:** enable **JWT access tokens** for the project (Project → General → Access Token Type = JWT). If you must use opaque tokens, replace `Verify` with RFC 7662 introspection. This document assumes JWT access tokens.

### 4.2 Zitadel setup (minimal)

1. Create a Zitadel instance and an **Organization** per Chitra tenant (or use the default org for a single-tenant deployment).
2. Create a **Project** (e.g., `chitra`).
3. Create two applications:
   - `chitra-web` — **User Agent / Native** application, Authorization Code + PKCE.
   - `chitra-api` — **API** application (or use the project ID as the audience).
4. Enable **JWT** access tokens for the project.
5. Ensure the token contains:
   - `sub` — user ID.
   - `urn:zitadel:iam:org:id` — active organization ID.
   - `aud` — includes the API audience (`chitra-api` client ID or project ID).
6. If the SPA needs to call the API with the API audience, request the Zitadel audience scope:
   `urn:zitadel:iam:org:project:id:<PROJECT_ID>:aud`.
7. For workers/authz-sync, create **machine users** with client credentials and grant only the scopes they need.

### 4.3 Config changes (`internal/config/config.go`)

Add fields to `Config`:

```go
type Config struct {
    // ... existing fields ...

    AuthMode string

    // OIDC (used when AuthMode == "oidc")
    OIDCIssuer      string
    OIDCAudience    string
    OIDCOrgClaim    string
    OIDCUserClaim   string
    OIDCHTTPTimeout time.Duration
}
```

Defaults in `Load()`:

```go
AuthMode:        getEnv("CHITRA_AUTH_MODE", "development-header"),
OIDCIssuer:      getEnv("CHITRA_OIDC_ISSUER", ""),
OIDCAudience:    getEnv("CHITRA_OIDC_AUDIENCE", ""),
OIDCOrgClaim:    getEnv("CHITRA_OIDC_ORG_CLAIM", "urn:zitadel:iam:org:id"),
OIDCUserClaim:   getEnv("CHITRA_OIDC_USER_CLAIM", "sub"),
OIDCHTTPTimeout: getDuration("CHITRA_OIDC_HTTP_TIMEOUT", 10*time.Second),
```

Replace the blanket non-local rejection in `Validate()` with mode-aware validation:

```go
isLocal := c.Environment == "local" || c.Environment == "development"
if isLocal {
    if c.AuthMode != "development-header" && c.AuthMode != "oidc" {
        errs = append(errs, errors.New("local environments require CHITRA_AUTH_MODE=development-header or oidc"))
    }
    if c.AWSEndpoint == "" {
        errs = append(errs, errors.New("local environments require AWS_ENDPOINT_URL"))
    } else if err := validateLocalEndpoint(c.AWSEndpoint); err != nil {
        errs = append(errs, err)
    }
    if c.SpiceDBPresharedKey == "chitra-local-key" && c.Environment == "development" {
        errs = append(errs, errors.New("development must not use the default local SpiceDB key"))
    }
} else {
    if c.AuthMode != "oidc" {
        errs = append(errs, errors.New("non-local environments require CHITRA_AUTH_MODE=oidc"))
    }
    if c.OIDCIssuer == "" {
        errs = append(errs, errors.New("CHITRA_OIDC_ISSUER is required when CHITRA_AUTH_MODE=oidc"))
    } else if u, err := url.Parse(c.OIDCIssuer); err != nil || u.Scheme != "https" {
        errs = append(errs, errors.New("CHITRA_OIDC_ISSUER must be an https URL"))
    }
    if c.OIDCAudience == "" {
        errs = append(errs, errors.New("CHITRA_OIDC_AUDIENCE is required when CHITRA_AUTH_MODE=oidc"))
    }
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
```

Add environment variables to `.env.example`:

```sh
# local development
CHITRA_ENV=local
CHITRA_AUTH_MODE=development-header

# OIDC (required when CHITRA_AUTH_MODE=oidc, and for non-local environments)
CHITRA_OIDC_ISSUER=https://zitadel.example.com
CHITRA_OIDC_AUDIENCE=chitra-api
CHITRA_OIDC_ORG_CLAIM=urn:zitadel:iam:org:id
CHITRA_OIDC_USER_CLAIM=sub
CHITRA_OIDC_HTTP_TIMEOUT=10s
```

### 4.4 New package: `internal/authn/oidc.go`

```go
package authn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

var (
	ErrMissingToken  = errors.New("missing bearer token")
	ErrInvalidToken  = errors.New("invalid bearer token")
	ErrMissingClaims = errors.New("token is missing required claims")
)

type Claims struct {
	Subject string
	OrgID   string
}

type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (Claims, error)
}

type OIDCVerifier struct {
	verifier  *oidc.IDTokenVerifier
	orgClaim  string
	userClaim string
	client    *http.Client
}

// NewOIDCVerifier performs OIDC discovery and builds a JWT verifier.
// The issuer must be the exact issuer URL (no trailing slash).
func NewOIDCVerifier(
	ctx context.Context,
	issuer, audience, orgClaim, userClaim string,
	timeout time.Duration,
) (*OIDCVerifier, error) {
	if issuer == "" || audience == "" {
		return nil, errors.New("oidc issuer and audience are required")
	}
	client := &http.Client{Timeout: timeout}
	ctx = oidc.ClientContext(ctx, client)

	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider: %w", err)
	}
	if orgClaim == "" {
		orgClaim = "urn:zitadel:iam:org:id"
	}
	if userClaim == "" {
		userClaim = "sub"
	}
	return &OIDCVerifier{
		verifier:  provider.Verifier(&oidc.Config{ClientID: audience}),
		orgClaim:  orgClaim,
		userClaim: userClaim,
		client:    client,
	}, nil
}

func (v *OIDCVerifier) Verify(ctx context.Context, rawToken string) (Claims, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Claims{}, ErrMissingToken
	}
	ctx = oidc.ClientContext(ctx, v.client)

	token, err := v.verifier.Verify(ctx, rawToken)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	var claims map[string]any
	if err := token.Claims(&claims); err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	subject := stringClaim(claims, v.userClaim)
	orgID := stringClaim(claims, v.orgClaim)
	if subject == "" || orgID == "" {
		return Claims{}, fmt.Errorf("%w: %s/%s", ErrMissingClaims, v.userClaim, v.orgClaim)
	}
	return Claims{Subject: subject, OrgID: orgID}, nil
}

func stringClaim(claims map[string]any, key string) string {
	value, ok := claims[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}
```

**Notes**

- `oidc.IDTokenVerifier.Verify` validates signature (JWKS), `iss`, `aud`, `exp`, and `nbf`.
- JWKS is cached and refreshed by `go-oidc`; key rotation is handled automatically.
- For Keycloak, set `CHITRA_OIDC_ORG_CLAIM` to your custom org mapper (e.g., `org_id`). For Auth0/WorkOS, use the claim that carries the tenant.
- If your IdP emits an array of orgs, extend `stringClaim` or add a `stringSliceClaim` and validate the requested org against it.

### 4.5 Middleware changes (`internal/httpapi/auth.go`)

Replace the header-only middleware with a mode-aware authenticator:

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/SoftwareOnService/Chitra/internal/authn"
	"github.com/SoftwareOnService/Chitra/internal/config"
)

type Principal struct {
	OrgID  string
	UserID string
}

type principalContextKey struct{}

var identityID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

func Authentication(cfg config.Config, verifier authn.TokenVerifier) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			principal, err := authenticate(c, cfg, verifier)
			if err != nil {
				return err
			}
			ctx := context.WithValue(c.Request().Context(), principalContextKey{}, principal)
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

func authenticate(c *echo.Context, cfg config.Config, verifier authn.TokenVerifier) (Principal, error) {
	switch cfg.AuthMode {
	case "development-header":
		if !cfg.IsLocal() {
			return Principal{}, echo.NewHTTPError(http.StatusNotImplemented, "development authentication is not available in this environment")
		}
		orgID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-Org-ID"))
		userID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-User-ID"))
		if !identityID.MatchString(orgID) || !identityID.MatchString(userID) {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "valid X-Chitra-Org-ID and X-Chitra-User-ID headers are required")
		}
		return Principal{OrgID: orgID, UserID: userID}, nil

	case "oidc":
		raw, ok := bearerToken(c.Request())
		if !ok {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "missing bearer token")
		}
		if verifier == nil {
			return Principal{}, echo.NewHTTPError(http.StatusInternalServerError, "authentication is not configured")
		}
		claims, err := verifier.Verify(c.Request().Context(), raw)
		if err != nil {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "invalid bearer token")
		}
		principal := Principal{OrgID: claims.OrgID, UserID: claims.Subject}
		if !identityID.MatchString(principal.OrgID) || !identityID.MatchString(principal.UserID) {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "token contains invalid identity claims")
		}
		return principal, nil

	default:
		return Principal{}, echo.NewHTTPError(http.StatusNotImplemented, "configured authentication mode is not implemented")
	}
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	return token, true
}

func CurrentPrincipal(c *echo.Context) (Principal, error) {
	principal, ok := c.Request().Context().Value(principalContextKey{}).(Principal)
	if !ok {
		return Principal{}, errors.New("authenticated principal missing from request context")
	}
	return principal, nil
}
```

**Important:** `X-Chitra-Org-ID` is no longer used in `oidc` mode. The org comes from the token. Do not add a fallback to the header.

### 4.6 Wiring (`internal/httpapi/server.go` and `cmd/api/main.go`)

`internal/httpapi/server.go` — add the verifier to `API`:

```go
type API struct {
	cfg      config.Config
	store    repository.Store
	authz    authz.Authorizer
	objects  ObjectStore
	verifier authn.TokenVerifier
	log      *slog.Logger
	now      func() time.Time
}

func New(
	cfg config.Config,
	store repository.Store,
	authorizer authz.Authorizer,
	objects ObjectStore,
	verifier authn.TokenVerifier,
	logger *slog.Logger,
) *API {
	return &API{
		cfg:      cfg,
		store:    store,
		authz:    authorizer,
		objects:  objects,
		verifier: verifier,
		log:      logger,
		now:      time.Now,
	}
}

func (a *API) Register(e *echo.Echo) {
	e.GET("/healthz", a.health)
	e.GET("/readyz", a.ready)

	v1 := e.Group("/api/v1", Authentication(a.cfg, a.verifier))
	// ... routes unchanged ...
}
```

`cmd/api/main.go` — initialize the verifier and pass it in:

```go
var verifier authn.TokenVerifier
if cfg.AuthMode == "oidc" {
	v, err := authn.NewOIDCVerifier(
		ctx,
		cfg.OIDCIssuer,
		cfg.OIDCAudience,
		cfg.OIDCOrgClaim,
		cfg.OIDCUserClaim,
		cfg.OIDCHTTPTimeout,
	)
	if err != nil {
		logger.Error("create OIDC verifier", "error", err)
		os.Exit(1)
	}
	verifier = v
}

api := httpapi.New(cfg, store, authorizer, objects, verifier, logger)
```

### 4.7 Frontend (`web/`)

Add `oidc-client-ts`:

```sh
cd web
npm install oidc-client-ts
```

`web/src/lib/auth.ts`:

```ts
import { UserManager, WebStorageStateStore } from 'oidc-client-ts'

export const userManager = new UserManager({
  authority: import.meta.env.VITE_OIDC_ISSUER,
  client_id: import.meta.env.VITE_OIDC_CLIENT_ID,
  redirect_uri: `${window.location.origin}/auth/callback`,
  post_logout_redirect_uri: window.location.origin,
  response_type: 'code',
  scope: 'openid profile email',
  userStore: new WebStorageStateStore({ store: window.sessionStorage }),
  automaticSilentRenew: true,
})
```

`web/src/lib/api.ts` — replace static identity headers with a bearer token:

```ts
let accessTokenProvider: () => Promise<string | null> = async () => null

export function setAccessTokenProvider(provider: () => Promise<string | null>) {
  accessTokenProvider = provider
}

async function apiRequest<T>(path: string, init: RequestInit = {}, attempt = 0): Promise<T> {
  const headers = new Headers(init.headers)
  const token = await accessTokenProvider()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  // ... fetch unchanged ...
}
```

`web/src/main.tsx` — wire the provider and handle the callback:

```tsx
import { userManager } from './lib/auth'
import { setAccessTokenProvider } from './lib/api'

setAccessTokenProvider(async () => (await userManager.getUser())?.access_token ?? null)

if (window.location.pathname === '/auth/callback') {
  await userManager.signinRedirectCallback()
  window.history.replaceState({}, '', '/')
}

// Redirect to the IdP when there is no session.
const user = await userManager.getUser()
if (!user) {
  await userManager.signinRedirect()
}
```

Remove `VITE_CHITRA_ORG_ID` and `VITE_CHITRA_USER_ID` from `web/.env.example` and `web/src/env.d.ts` once the OIDC path is live.

**Security notes**

- Use PKCE (default in `oidc-client-ts`).
- Keep tokens in memory or `sessionStorage`; avoid `localStorage` for long-lived refresh tokens.
- For the strongest posture, use a BFF (Go) with HttpOnly, `Secure`, `SameSite` cookies and CSRF protection. In that case the API authenticates the session cookie and the BFF holds the tokens.
- Never put the org ID in a client-controlled header. If the user belongs to multiple orgs, request an org-scoped token from Zitadel (or validate the selected org against the token's memberships).

### 4.8 Tests (`internal/httpapi/auth_test.go`)

```go
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SoftwareOnService/Chitra/internal/authn"
	"github.com/SoftwareOnService/Chitra/internal/config"
)

type stubVerifier struct {
	claims authn.Claims
	err    error
}

func (s stubVerifier) Verify(context.Context, string) (authn.Claims, error) {
	return s.claims, s.err
}

func TestAuthenticationOIDC(t *testing.T) {
	e := echo.New()
	cfg := config.Config{Environment: "production", AuthMode: "oidc"}
	e.Use(Authentication(cfg, stubVerifier{claims: authn.Claims{Subject: "user-1", OrgID: "org-1"}}))
	e.GET("/whoami", func(c *echo.Context) error {
		p, err := CurrentPrincipal(c)
		require.NoError(t, err)
		return c.JSON(http.StatusOK, p)
	})

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("X-Chitra-Org-ID", "attacker-org")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"OrgID":"org-1"`)
	assert.NotContains(t, rec.Body.String(), "attacker-org")
}

func TestAuthenticationOIDCRejectsMissingToken(t *testing.T) {
	e := echo.New()
	e.Use(Authentication(config.Config{Environment: "production", AuthMode: "oidc"}, stubVerifier{}))
	e.GET("/x", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestDevelopmentHeaderRejectedOutsideLocal(t *testing.T) {
	e := echo.New()
	e.Use(Authentication(config.Config{Environment: "production", AuthMode: "development-header"}, nil))
	e.GET("/x", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Chitra-Org-ID", "org-1")
	req.Header.Set("X-Chitra-User-ID", "user-1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotImplemented, rec.Code)
}
```

Add an integration-style test against a local IdP (or a test JWKS server) before enabling non-local startup. At minimum, test:

- Valid token → 200, principal from token.
- Missing/expired/wrong-signature token → 401.
- Wrong `aud` → 401.
- Wrong `iss` → 401.
- Token without org claim → 401.
- `X-Chitra-Org-ID` cannot override the token org.
- `development-header` outside local → 501.

### 4.9 Migration and compatibility

1. Keep `CHITRA_AUTH_MODE=development-header` for local development until the OIDC path is tested.
2. Add `CHITRA_AUTH_MODE=oidc` support and the verifier.
3. Run both modes in CI: unit tests for the middleware and a local integration test with a disposable IdP (or a test JWKS server).
4. Only then relax the non-local startup guard (Section 4.3).
5. Remove `X-Chitra-Org-ID`/`X-Chitra-User-ID` from the frontend and docs.
6. Rotate any credentials that were used during development.

---

## 5. Authorization implementation

### 5.1 Principles

1. **Authentication precedes authorization.** Every route under `/api/v1` goes through `Authentication`.
2. **Org comes from the token.** No client-controlled org in the authorization path.
3. **Every resource is org-scoped.** `GetFolder`/`GetAsset`/`ListFolderContents` already build keys from `orgID`; keep it that way.
4. **Fail closed.** `ensureFolderChainSynced` and `ensureAssetSynced` return `409` when authz is stale. Do not add a fallback that allows access.
5. **Fully consistent checks.** `SpiceDB.Check` uses `Consistency_FullyConsistent`; keep it for permission decisions.
6. **Least privilege.** `view` for reads, `edit` for mutations, `download_original` for originals.
7. **Audit every permission change.** Log actor, org, resource, relation, subject, and action.

### 5.2 Org binding (required)

The current `Principal` is correct in shape, but its source must change. With the OIDC middleware in Section 4.5, `Principal.OrgID` comes from the token. Verify this invariant in code review:

- No handler reads `X-Chitra-Org-ID`.
- No handler accepts an `org_id` field from the request body.
- `repository` functions receive `principal.OrgID`, never a raw header/body value.

If you need multi-org selection:

```go
// Pseudo-code: validate a requested org against token memberships.
requested := strings.TrimSpace(c.Request().Header.Get("X-Chitra-Org-ID"))
if requested != "" && requested != claims.OrgID {
    // Only allow if the token explicitly lists the requested org.
    if !slices.Contains(claims.OrgIDs, requested) {
        return echo.NewHTTPError(http.StatusForbidden, "organization is not available to this principal")
    }
}
```

Prefer org-scoped tokens over a selector header.

### 5.3 SpiceDB schema

No schema change is required. The existing model is sound:

```zed
definition user {}

definition team {
    relation admin: user
    relation member: user
    permission manage = admin
}

definition folder {
    relation parent: folder
    relation editor: user | team#member
    relation viewer: user | team#member
    permission edit = editor + parent->edit
    permission view = viewer + edit + parent->view
}

definition asset {
    relation parent_folder: folder
    relation downloader: user | team#member
    relation viewer: user | team#member
    permission view_preview = viewer + downloader + parent_folder->view
    permission download_original = downloader + parent_folder->edit
    permission edit = parent_folder->edit
}
```

Optional additions if you need org-level roles:

```zed
definition organization {
    relation admin: user
    relation member: user
    permission manage = admin
}
```

Only add this if you also write `organization` relationships and scope IDs by org. It is not needed for the current folder/asset model.

### 5.4 Handler checks (keep, tighten)

The handlers already call `authorizeFolder`/`authorizeAsset` before acting. Keep these rules:

| Endpoint | Required permission | Notes |
|----------|---------------------|-------|
| `POST /folders` | `edit` on parent | New folder inherits parent visibility |
| `GET /folders/:id` | `view` | Org-scoped fetch |
| `GET /folders/:id/contents` | `view` | Lists only the folder's children |
| `POST /assets/init-upload` | `edit` on folder | Presigned URL only after check |
| `POST /assets/:id/complete-upload` | `edit` on asset's folder | Consider requiring uploader identity |
| `GET /assets/:id` | `view_preview` | Metadata |
| `GET /assets/:id/url?variant=preview` | `view_preview` | Preview key only |
| `GET /assets/:id/url?variant=original` | `download_original` | Add `Status == READY` check (S-06) |
| `PATCH /assets/:id/move` | `edit` on source and target | Already checks both |
| `POST /permissions` | `edit`/`manage` | Log the change |

**S-06 fix in `getAssetURL`:**

```go
case "original":
    if asset.Status != domain.AssetReady {
        return echo.NewHTTPError(http.StatusConflict, "asset is not validated yet")
    }
    if _, err := a.objects.Head(c.Request().Context(), asset.OriginalKey); err != nil {
        if errors.Is(err, storage.ErrObjectNotFound) {
            return echo.NewHTTPError(http.StatusConflict, "upload is not complete")
        }
        return err
    }
    key = asset.OriginalKey
    contentType = asset.ContentType
    disposition = "attachment"
```

Alternatively, validate magic bytes in `completeUpload` before `MarkUploadCompleted`:

```go
// After VerifyObject and before MarkUploadCompleted:
if err := a.validateUploadedBytes(ctx, asset); err != nil {
    _ = a.objects.Delete(ctx, asset.OriginalKey)
    return mapError(err)
}
```

Implement `validateUploadedBytes` by downloading a bounded prefix (or the whole object for small files) and running the same `mimetype` check the worker uses. Keep the worker check as defense-in-depth.

### 5.5 Optional: sync IdP groups to SpiceDB teams

If Zitadel groups should map to SpiceDB `team` membership, add a small sync job (not on the request path):

```go
func syncTeamMembership(ctx context.Context, a authz.Authorizer, orgID, teamID string, userIDs []string) error {
    // Revoke stale members, then grant current members.
    if _, err := a.DeleteSubjectRelationships(ctx, orgID, "team", teamID); err != nil {
        return err
    }
    for _, userID := range userIDs {
        if _, err := a.WriteRelationship(ctx, authz.RelationshipChange{
            OrgID:        orgID,
            ResourceType: "team",
            ResourceID:   teamID,
            Relation:     "member",
            SubjectType:  "user",
            SubjectID:    userID,
            Grant:        true,
        }); err != nil {
            return err
        }
    }
    return nil
}
```

Do not use this to duplicate folder/asset permissions; use it only to mirror coarse group membership.

### 5.6 Audit logging

Add structured logging to `changePermission` after the relationship write:

```go
a.log.Info("authorization change",
    "org_id", principal.OrgID,
    "actor_user_id", principal.UserID,
    "resource_type", request.ResourceType,
    "resource_id", request.ResourceID,
    "relation", request.Relation,
    "subject_type", request.SubjectType,
    "subject_id", request.SubjectID,
    "action", request.Action,
    "zed_token", token,
)
```

Also log denied checks at `Warn` level in `authorizeFolder`/`authorizeAsset` (without leaking resource existence to the client):

```go
if err := a.authz.Check(...); err != nil {
    if errors.Is(err, authz.ErrDenied) {
        a.log.Warn("authorization denied",
            "org_id", principal.OrgID,
            "user_id", principal.UserID,
            "resource_type", "folder",
            "resource_id", folderID,
            "permission", permission,
        )
    }
    return nil, err
}
```

Ship logs to a tamper-evident store and alert on repeated denials or permission changes outside normal patterns.

### 5.7 Tests

Add a fake authorizer and test the handler-level invariants:

```go
type fakeAuthorizer struct {
    checks []authz.CheckRequest
    err    error
}

func (f *fakeAuthorizer) Check(_ context.Context, req authz.CheckRequest) error {
    f.checks = append(f.checks, req)
    return f.err
}
// Implement the remaining authz.Authorizer methods as no-ops for the test.

func TestGetAssetURLRequiresDownloadPermission(t *testing.T) {
    // Build an API with fakeAuthorizer{err: authz.ErrDenied}.
    // Call GET /api/v1/assets/<id>/url?variant=original.
    // Assert 403 and that Check was called with permission "download_original".
}

func TestChangePermissionRequiresEdit(t *testing.T) {
    // fakeAuthorizer{err: authz.ErrDenied}
    // POST /api/v1/permissions with action=grant.
    // Assert 403 and no WriteRelationship call.
}

func TestOrgScoping(t *testing.T) {
    // Principal{OrgID:"org-a"} requests an asset that only exists under org-b.
    // Assert 404 and that no SpiceDB check was made for org-b.
}
```

Also test the fail-closed path:

- `AuthzVersion != SyncedAuthzVersion` → `409`.
- Deep folder chain (>64) → `409`.
- Missing parent → `404` (no parent edge created).

---

## 6. Hardening

### 6.1 HTTP server

In `cmd/api/main.go`:

```go
e := echo.New()
e.Use(middleware.RequestLogger())
e.Use(middleware.Recover())
e.Use(middleware.BodyLimit("1M"))   // adjust per endpoint
e.Use(middleware.Secure())          // X-Content-Type-Options, X-Frame-Options, etc.
api.Register(e)
```

If your Echo v5 minor does not provide `middleware.BodyLimit`, use:

```go
e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
    return func(c *echo.Context) error {
        c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20)
        return next(c)
    }
})
```

Use an explicit `http.Server` for timeouts:

```go
srv := &http.Server{
    Addr:              cfg.HTTPAddr,
    Handler:           e,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       30 * time.Second,
    WriteTimeout:      2 * time.Minute,
    IdleTimeout:       120 * time.Second,
}

go func() {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    _ = srv.Shutdown(shutdownCtx)
}()

if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
    logger.Error("API stopped", "error", err)
    os.Exit(1)
}
```

Rate limiting:

- Put global limits at the edge/gateway.
- Add a per-principal token bucket for `init-upload`, `complete-upload`, `permissions`, and `url` endpoints.
- Add per-org quotas for storage and concurrent multipart uploads.

### 6.2 Media pipeline

- Run FFmpeg/FFprobe in a sandbox:
  - container with `--network none`, `--read-only`, `--cap-drop ALL`, `--security-opt no-new-privileges`, non-root user;
  - `--pids-limit`, `--memory`, `--cpus`, and a wall-clock timeout.
- Add `-protocol_whitelist file,pipe` and `-nostdin`.
- Force the demuxer from the detected MIME type where practical.
- Keep FFmpeg patched and track CVEs.
- Validate magic bytes before marking an upload complete or serving originals (S-06).
- Consider libvips for images to reduce the attack surface and memory use.

### 6.3 Storage and infrastructure

Add to `infra/terraform/s3.tf`:

```hcl
resource "aws_s3_bucket_server_side_encryption_configuration" "media" {
  bucket = aws_s3_bucket.media.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "aws:kms"
    }
    bucket_key_enabled = true
  }
}

resource "aws_s3_bucket_versioning" "media" {
  bucket = aws_s3_bucket.media.id
  versioning_configuration {
    status = "Enabled"
  }
}

data "aws_iam_policy_document" "media_tls" {
  statement {
    sid    = "DenyInsecureTransport"
    effect = "Deny"
    actions = ["s3:*"]
    resources = [
      aws_s3_bucket.media.arn,
      "${aws_s3_bucket.media.arn}/*",
    ]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "media" {
  bucket = aws_s3_bucket.media.id
  policy = data.aws_iam_policy_document.media_tls.json
}
```

Also:

- Enable S3 server access logging (or CloudTrail data events).
- Restrict CORS to the actual origins and headers.
- Use IAM roles / IRSA / EKS Pod Identity for the API and workers; no static keys.
- Enable DynamoDB point-in-time recovery for production (`dynamodb.tf` currently disables it).

### 6.4 SpiceDB

`compose.yaml`:

```yaml
services:
  spicedb:
    image: authzed/spicedb:v1.57.1
    command:
      - serve
      - --grpc-preshared-key
      - ${CHITRA_SPICEDB_PRESHARED_KEY:?set a local SpiceDB key}
      - --telemetry-endpoint
      - ""
      - --skip-release-check
    ports:
      - "127.0.0.1:50051:50051"
```

- Do not publish `9090` unless you need metrics; bind it to loopback if you do.
- Use a unique local key per developer; never commit it.
- For production, use TLS/mTLS and a secret manager.
- Keep `FullyConsistent` checks for authorization decisions.

### 6.5 Secrets

- Remove default secrets from committed files; use `.env` (gitignored) or a secret manager.
- Rotate the SpiceDB key and any IdP client secrets.
- Never log tokens, presigned URLs, or `Authorization` headers.
- Ensure `RequestLogger` does not log headers (it currently logs method/path/status only).

---

## 7. Rollout checklist

### Authentication

- [ ] Choose IdP (recommended: Zitadel).
- [ ] Create project + SPA (PKCE) and API applications.
- [ ] Enable JWT access tokens.
- [ ] Configure `aud` and org claims.
- [ ] Add `internal/authn/oidc.go`.
- [ ] Add OIDC config fields and validation.
- [ ] Replace `Authentication` middleware.
- [ ] Wire the verifier in `cmd/api/main.go` and `httpapi.New`.
- [ ] Add middleware tests (valid/missing/expired/wrong-aud/wrong-iss/missing-org/header-override).
- [ ] Update frontend to PKCE + `Authorization: Bearer`.
- [ ] Remove `X-Chitra-Org-ID`/`X-Chitra-User-ID` from the frontend and docs.
- [ ] Run a local integration test against a disposable IdP.
- [ ] Only then allow non-local startup.

### Authorization

- [ ] Verify no handler reads org/user identity from headers or bodies in `oidc` mode.
- [ ] Keep org-scoped repository keys.
- [ ] Add `AssetReady`/validated check before serving originals.
- [ ] Add audit logs for permission changes and denials.
- [ ] Add handler tests with a fake authorizer.
- [ ] Document the permission matrix (Section 5.4).
- [ ] Review SpiceDB relationships after the first production sync.

### Hardening

- [ ] Body limit + server timeouts.
- [ ] Security headers.
- [ ] Rate limits and upload quotas.
- [ ] FFmpeg sandbox + protocol whitelist.
- [ ] S3 SSE/versioning/TLS-only policy/access logs.
- [ ] SpiceDB loopback binding + unique key.
- [ ] Rotate secrets; remove defaults from committed files.
- [ ] Enable DynamoDB PITR for production.
- [ ] Penetration test the authenticated API.

---

## 8. File-by-file change summary

| File | Change |
|------|--------|
| `internal/config/config.go` | Add OIDC fields/defaults; replace non-local rejection with mode-aware validation |
| `internal/authn/oidc.go` | **New** — OIDC discovery, JWKS verification, claim extraction |
| `internal/httpapi/auth.go` | Replace header-only middleware with `development-header` + `oidc` modes; add bearer parsing |
| `internal/httpapi/server.go` | Add `verifier` to `API`; pass to `Authentication` |
| `internal/httpapi/handlers.go` | Require `AssetReady` before original presign; add audit logging in `changePermission` |
| `cmd/api/main.go` | Initialize OIDC verifier; add body limit, secure headers, server timeouts |
| `internal/httpapi/auth_test.go` | **New** — middleware tests |
| `internal/httpapi/handlers_test.go` | Add handler-level authz tests with a fake authorizer |
| `web/src/lib/auth.ts` | **New** — `oidc-client-ts` user manager |
| `web/src/lib/api.ts` | Send `Authorization: Bearer`; remove static identity headers |
| `web/src/main.tsx` | Wire token provider; handle login callback |
| `web/.env.example` | Replace `VITE_CHITRA_*` with `VITE_OIDC_*` |
| `web/src/env.d.ts` | Update env typings |
| `.env.example` | Add OIDC variables |
| `compose.yaml` | Bind SpiceDB to loopback; load key from env |
| `infra/terraform/s3.tf` | Add SSE, versioning, TLS-only policy |
| `infra/terraform/dynamodb.tf` | Enable PITR for production |
| `README.md` | Document OIDC setup; remove header-auth as a production option |

---

## 9. Library and IdP recommendation (summary)

**Recommended:** **Zitadel** (OIDC IdP) + **`github.com/coreos/go-oidc/v3/oidc`** and **`golang.org/x/oauth2`** (Go resource server), with **`oidc-client-ts`** in the SPA.

**Why Zitadel**

- Native **organizations** map to Chitra's `OrgID`.
- JWT claims carry org and user identity; you can delete `X-Chitra-Org-ID` as an authority.
- Machine users for workers/authz-sync.
- Self-hosted, open source, lighter than Keycloak, modern API.

**Why `go-oidc`**

- Handles OIDC discovery, JWKS caching/rotation, and `iss`/`aud`/`exp` validation.
- Avoids hand-rolled JWT pitfalls (algorithm confusion, missing audience checks).
- Use `github.com/golang-jwt/jwt/v5` + `github.com/MicahParks/keyfunc/v3` only for non-OIDC JWTs or custom validation; use `github.com/lestrrat-go/jwx/v3` for advanced JOSE.

**Alternatives**

- **Keycloak** — choose if you need maximum enterprise maturity, SAML/AD/LDAP, or already run it. Heavier, realm-based multi-tenancy.
- **Authentik** — simpler self-hosted option; good UI; fewer multi-tenant primitives.
- **Ory (Kratos/Hydra)** — modular Go stack; skip Keto to avoid overlapping with SpiceDB.
- **WorkOS / Auth0 / Clerk** — fastest SaaS integration; consider data residency, cost, and lock-in. WorkOS is strong for B2B SSO.

**Do not** replace SpiceDB with IdP roles. Keep the IdP for identity/org membership and SpiceDB for fine-grained folder/asset/team permissions.

---

## 10. References

- OWASP ASVS 4.0 — Authentication, Access Control, API Security.
- OWASP Cheat Sheet: Authorization, Authentication, File Upload, SSRF.
- RFC 6749 / RFC 7636 (OAuth 2.0 / PKCE), RFC 7519 (JWT), RFC 7662 (token introspection).
- `github.com/coreos/go-oidc/v3`
- Zitadel docs: OIDC, organizations, JWT access tokens, machine users.
- SpiceDB docs: schema, consistency, `CheckPermission`.

---

## 11. Implementation status (applied)

The following findings are implemented in the repository:

| Finding | Status | Where |
|---------|--------|-------|
| S-01 No authentication | Fixed | `internal/authn/oidc.go`, `internal/httpapi/auth.go`, `cmd/api/main.go` |
| S-02 Client-controlled tenant | Fixed | Org comes from the verified token claim; headers ignored in OIDC mode |
| S-03 Unbounded bodies/timeouts | Fixed | `internal/httpapi/hardening.go`, `cmd/api/main.go` |
| S-05 SpiceDB exposure | Fixed | `compose.yaml` binds SpiceDB to `127.0.0.1` |
| S-06 Originals before validation | Fixed | `getAssetURL` requires `READY` for originals |
| S-07 No rate limits | Fixed | Per-IP token bucket, Cloudflare `CF-Connecting-IP` support |
| S-09 Missing security headers | Fixed | `SecurityHeaders` middleware |
| S-10 No auth tests | Fixed | `internal/authn/oidc_test.go`, `internal/httpapi/auth_test.go`, `hardening_test.go`, `download_test.go` |

Still recommended operationally:

- S-04: run FFmpeg in a sandbox/container with a seccomp profile and strict protocol whitelist.
- S-08: add S3 SSE-KMS, versioning, and a TLS-only bucket policy in Terraform.
- S-11: restrict `changePermission` subject IDs to org members.
- S-12: decide whether video previews need watermarks.

Frontend changes:

- `web/src/lib/auth-config.ts`, `web/src/lib/auth.ts` — Zitadel PKCE client.
- `web/src/components/sign-in-page.tsx` — branded sign-in page with Google and email.
- `web/src/components/auth-provider.tsx` — session gate, silent renew, sign-out.
- `web/src/lib/api.ts` — bearer token; development headers only when OIDC is unconfigured.

Deployment: see `docs/authentication.md` for Zitadel, Google, and Cloudflare Tunnel setup.

Verification:

```sh
go test ./...
cd web && npm test && npm run build
```

---

## 12. Re-audit (2026-12-09)

A second pass reviewed the implemented authentication, authorization, HTTP
hardening, storage presigning, and frontend session code. The pass traced
attacker-controlled input to each sink and re-ran the Go and web test suites.

### New findings

| ID | Severity | Finding | Status |
|----|----------|---------|--------|
| R-01 | Low | Authenticated JSON responses (tenant metadata, presigned URLs) had no explicit cache policy. | **Fixed** — `Cache-Control: no-store` added to `SecurityHeaders`. |
| R-02 | Low | Copy-pasted OIDC issuer values with a trailing slash would not match the token `iss`. | **Fixed** — `readOidcSettings` strips trailing slashes. |
| R-03 | Low | Sign-out failed closed only if the provider exposed an end-session endpoint. | **Fixed** — `signOut` clears local state and returns to `/` on failure. |
| R-04 | Low | The API emits no CORS headers, so a cross-origin SPA deployment would silently fail. | **Documented** — serve SPA and API same-origin, or add an allow-list. |
| R-05 | Low | The API CSP does not apply to the static SPA; `sessionStorage` tokens depend on the SPA host's CSP. | **Documented** — set CSP at the static host/Cloudflare. |
| R-06 | Medium | `CHITRA_TRUST_PROXY_HEADERS=true` trusts `CF-Connecting-IP`/`X-Forwarded-For`; a directly reachable origin could be spoofed. | **Accepted with controls** — bind the API to loopback and keep the origin tunnel-only. |
| R-07 | Low | In-memory rate limits are per process, not global. | **Accepted** — enforce global quotas at Cloudflare/gateway for multi-instance. |
| R-08 | Info | JWT revocation is bounded by token lifetime. | **Accepted** — short access-token lifetime; revoke the Zitadel session for immediate lockout. |
| R-09 | Low | Silent renew loads `/auth/silent-callback` in a same-origin iframe; a strict SPA CSP/XFO or missing history fallback would break renewal. | **Documented** — allow same-origin framing for that route and serve `index.html`, or use `offline_access` refresh tokens. |

### Controls re-verified

- Token signature, issuer, audience, expiry, and not-before are validated by
  `coreos/go-oidc/v3` against the provider JWKS; the org and user come only from
  verified claims (`internal/authn/oidc.go`, `internal/httpapi/auth.go`).
- Development identity headers return `501` outside local environments, and are
  ignored in OIDC mode.
- JSON bodies are capped and the server sets read-header, read, write, and idle
  timeouts plus a maximum header size.
- Security headers include CSP, `nosniff`, `DENY`, `no-referrer`,
  `Permissions-Policy`, CORP, `X-Permitted-Cross-Domain-Policies`, HSTS outside
  local, and `Cache-Control: no-store`.
- Rate limiting uses a per-IP token bucket and reads `CF-Connecting-IP` only when
  proxy headers are explicitly trusted.
- Originals require `READY`; previews require `READY` and use watermarked
  derivatives.
- Presigned PUT/part URLs bind `Content-Length` and content type; completion
  re-verifies size and content type before the asset is marked uploaded.
- Filenames reject path separators and control characters, and
  `Content-Disposition` is built with `mime.FormatMediaType`, preventing header
  injection.
- S3 public access is blocked in Terraform, and SpiceDB/Floci are loopback-only
  in Compose.

### Residual risks

S-04 (FFmpeg sandbox), S-08 (S3 SSE-KMS/versioning/TLS-only policy), and S-11
(validate grant subjects against org membership) remain open. S-12 is a product
decision. See `docs/authentication.md` §5 for the operational requirements.

