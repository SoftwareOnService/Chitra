# Authentication and Cloudflare Tunnel deployment

Chitra uses **Zitadel** as the OpenID Connect identity provider and **SpiceDB**
for fine-grained authorization. The browser signs in to Zitadel with PKCE, then
sends the resulting access token to the Go API as a bearer token. The API
verifies the token and derives the tenant (`org_id`) from a Zitadel claim; the
client can no longer choose its own tenant.

```
Browser ──PKCE──> Zitadel ──Google / email──> User
   │                  │
   │ access token     │ JWKS + discovery
   ▼                  ▼
Chitra API ──────> SpiceDB (permissions)
```

## 1. Zitadel setup

1. Create a Zitadel instance and an organization for each tenant (or use
   Zitadel's organization feature for multi-tenancy).
2. Create a project, for example `Chitra`. Copy the **project ID**; it is the
   API audience (`CHITRA_OIDC_AUDIENCE`). Zitadel access tokens carry project
   IDs in `aud`, not the SPA client ID.
3. Create a **Web** application of type `User Agent` with authentication method
   `PKCE`. Add redirect URIs:
   - `https://app.example.com/auth/callback`
   - `https://app.example.com/auth/silent-callback`
   - Post-logout: `https://app.example.com/`
   The application's client ID goes in `VITE_OIDC_CLIENT_ID`.
4. Enable **Google** under Identity Providers → Google. Add the Google OAuth
   client ID/secret from Google Cloud Console. Copy the Zitadel IdP ID into
   `VITE_OIDC_GOOGLE_IDP_ID` so the Google button jumps straight to Google.
5. Ensure the access token contains the project audience and an organization
   claim. Request these scopes from the SPA:
   - `urn:zitadel:iam:org:project:id:<project-id>:aud` — puts the project ID in
     `aud`.
   - `urn:zitadel:iam:org:id` — includes `urn:zitadel:iam:org:id` when your
     instance does not add it by default.
   Set them through `VITE_OIDC_SCOPE`. Zitadel emits
   `urn:zitadel:iam:org:id` by default on most instances; if you use a custom
   claim, set `CHITRA_OIDC_ORG_CLAIM`.
6. Set the token type to JWT and keep the access-token lifetime short
   (5–15 minutes). The SPA silently renews it.

### API configuration

```sh
CHITRA_ENV=production
CHITRA_AUTH_MODE=oidc
CHITRA_OIDC_ISSUER=https://zitadel.example.com
# Zitadel project ID (the access-token audience), not the SPA client ID.
CHITRA_OIDC_AUDIENCE=<zitadel-project-id>
CHITRA_OIDC_ORG_CLAIM=urn:zitadel:iam:org:id
CHITRA_OIDC_USER_CLAIM=sub
CHITRA_OIDC_HTTP_TIMEOUT=10s
```

The API refuses to start in staging/production unless `CHITRA_AUTH_MODE=oidc`
and the issuer is an HTTPS URL. `development-header` authentication is rejected
outside local environments.

### Web configuration

```sh
VITE_OIDC_ISSUER=https://zitadel.example.com
VITE_OIDC_CLIENT_ID=<web application client id>
VITE_OIDC_GOOGLE_IDP_ID=<google idp id>
VITE_OIDC_SCOPE=openid profile email urn:zitadel:iam:org:project:id:<project-id>:aud urn:zitadel:iam:org:id
```

When `VITE_OIDC_ISSUER` and `VITE_OIDC_CLIENT_ID` are empty, the SPA falls back
to local development identity headers. Those headers are never sent when OIDC
is configured.

## 2. Local Zitadel for testing

```sh
docker compose --profile idp up -d
```

Zitadel listens on `http://localhost:8081`. The first-instance admin is
`admin` / `Password1!` (change it immediately). Configure the project and
applications in the Zitadel console, then run the API with:

```sh
CHITRA_ENV=local
CHITRA_AUTH_MODE=oidc
CHITRA_OIDC_ISSUER=http://localhost:8081
CHITRA_OIDC_AUDIENCE=<zitadel-project-id>
```

Local mode permits an HTTP issuer for testing. Staging and production require
HTTPS.

## 3. Cloudflare Tunnel deployment

Cloudflare Tunnel is outbound-only: `cloudflared` connects to Cloudflare and
forwards requests to the origin, so no inbound firewall ports are needed.

### Recommended topology

Run `cloudflared` on the **host** and keep the API bound to loopback:

```sh
CHITRA_HTTP_ADDR=127.0.0.1:8080
CHITRA_TRUST_PROXY_HEADERS=true
```

`CHITRA_TRUST_PROXY_HEADERS=true` makes rate limiting read
`CF-Connecting-IP`. Only enable it when the API cannot be reached directly;
otherwise a client could spoof the header. Keep SpiceDB and Floci bound to
`127.0.0.1` as in `compose.yaml`.

Example `~/.cloudflared/config.yml`:

```yaml
tunnel: <tunnel-id>
credentials-file: /etc/cloudflared/<tunnel-id>.json

ingress:
  - hostname: app.example.com
    service: http://localhost:8080
  - service: http_status:404
```

Then:

```sh
cloudflared tunnel route dns <tunnel-name> app.example.com
cloudflared tunnel run <tunnel-name>
```

### Container alternative

If you run the connector from Compose:

```sh
CLOUDFLARE_TUNNEL_TOKEN=<token> docker compose --profile tunnel up -d
```

The connector reaches the host through `host.docker.internal`. In that case the
API must listen on an address reachable from the container, and you should
restrict the host firewall so only the Docker bridge can reach port 8080.

### TLS and headers

- TLS terminates at Cloudflare. Keep **Always Use HTTPS** and **HSTS** enabled
  in the Cloudflare dashboard.
- The API also emits HSTS outside local environments and sets
  `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, and a strict
  `Content-Security-Policy`.
- Do **not** expose SpiceDB (`50051`), Floci (`4566`), or Zitadel's admin port
  through the tunnel.
- Optionally put **Cloudflare Access** in front of the hostname for a second
  authentication layer. Chitra still validates the Zitadel token; Access is
  defense in depth, not a replacement.

### Rate limiting

The API applies an in-memory token bucket per client IP
(`CHITRA_RATE_LIMIT_RPS`, `CHITRA_RATE_LIMIT_BURST`). With multiple API
instances, also configure Cloudflare Rate Limiting rules or an API gateway so
limits are enforced globally.

## 4. Token and tenant rules

- The org ID comes only from the verified token claim. `X-Chitra-Org-ID` is
  ignored in OIDC mode.
- The API validates signature, issuer, audience, expiry, and not-before against
  the provider's JWKS. Keys rotate automatically.
- Tokens are stored in `sessionStorage` and renewed silently. Prefer a BFF with
  HttpOnly cookies if you need stronger XSS resistance.
- SpiceDB remains the source of truth for folder/asset permissions. Zitadel
  answers "who is this user and which org do they belong to?", not "can they
  download this asset?".
- Access tokens are bearer credentials. Keep them short-lived (5–15 minutes)
  and never log them. The API's request logger records method, path, status, and
  latency, not headers.

## 5. Security review (re-audit)

This section records the controls verified in the re-audit and the residual
risks that are accepted or operational.

### Verified controls

| Control | Evidence |
|---------|----------|
| Bearer-token verification (signature, `iss`, `aud`, `exp`, `nbf`, JWKS) | `internal/authn/oidc.go`, `internal/authn/oidc_test.go` |
| Tenant derived only from verified claims | `internal/httpapi/auth.go`, `internal/httpapi/auth_test.go` |
| Development headers rejected outside local | `internal/config/config.go`, `internal/httpapi/auth.go` |
| JSON body limit and server timeouts | `internal/httpapi/hardening.go`, `cmd/api/main.go` |
| Security headers + HSTS outside local | `internal/httpapi/hardening.go` |
| `Cache-Control: no-store` on API responses | `internal/httpapi/hardening.go` |
| Per-IP rate limiting with Cloudflare client IP | `internal/httpapi/hardening.go` |
| Originals only after `READY` | `internal/httpapi/handlers.go` |
| Presigned PUT binds size and content type | `internal/storage/s3.go` |
| Filename path/control-character validation | `internal/domain/media.go` |
| Content-Disposition built with `mime.FormatMediaType` | `internal/storage/s3.go` |
| S3 public access blocked | `infra/terraform/s3.tf` |
| SpiceDB and Floci bound to loopback | `compose.yaml` |

### Residual risks and required operations

1. **Same-origin or CORS.** The API does not enable CORS. Serve the SPA and API
   from the same hostname through Cloudflare Tunnel, or add an explicit
   allow-list if they must differ. Do not enable `Access-Control-Allow-Origin: *`
   for authenticated endpoints.
2. **SPA content security policy.** The Go API's strict CSP applies to API
   responses, not to the static SPA. Configure a CSP on the static host or at
   Cloudflare that allows the app's own scripts, the Zitadel origin in
   `connect-src`/`frame-src`, and the S3/Floci origin for uploads. This is the
   primary defense for tokens kept in `sessionStorage`. Do **not** send
   `frame-ancestors 'none'` or `X-Frame-Options: DENY` on
   `/auth/silent-callback`: silent renew loads that page in a same-origin
   iframe. Either allow same-origin framing for that route, or request
   `offline_access` and rely on refresh tokens instead of the iframe.
3. **SPA history fallback.** The static host must serve `index.html` for
   `/auth/callback` and `/auth/silent-callback`, otherwise the OIDC redirect
   returns a 404.
4. **Trusted proxy header.** `CHITRA_TRUST_PROXY_HEADERS=true` trusts
   `CF-Connecting-IP` and `X-Forwarded-For`. Only enable it when the origin is
   unreachable except through Cloudflare Tunnel; otherwise a client can spoof
   the header and bypass per-IP limits. Prefer removing the
   `X-Forwarded-For` fallback when only Cloudflare fronts the API.
5. **Multi-instance rate limits.** The token bucket is process-local. Use
   Cloudflare Rate Limiting or a shared limiter when running more than one API
   instance.
6. **Revocation latency.** JWT validation cannot revoke an already-issued token
   before expiry. Keep access tokens short and revoke the Zitadel session or
   user when immediate lockout is required.
7. **Grant subjects (S-11).** `POST /permissions` validates subject format and
   org-scopes the SpiceDB object, but does not confirm that a user subject is
   already a member of the org. A user with `edit` can pre-grant access to an
   arbitrary user ID; if that ID later joins the org, the grant applies. Add an
   org-membership check when a user directory is available.
8. **Media sandbox (S-04).** FFmpeg still runs in the worker process. Run it in
   a container or sandbox with a seccomp profile, no network, and a strict
   protocol whitelist.
9. **Storage hardening (S-08).** Add S3 SSE-KMS, versioning, and a TLS-only
   bucket policy in Terraform for production.

## 6. Verification checklist

- [ ] `GET /api/v1/folders/...` without a token returns `401`.
- [ ] A token from another audience returns `401`.
- [ ] A token without the org claim returns `401`.
- [ ] `X-Chitra-Org-ID` cannot override the token's org.
- [ ] `development-header` mode returns `501` outside local.
- [ ] Google sign-in redirects through Zitadel and returns to
      `/auth/callback`.
- [ ] Sign-out clears the session and returns to the sign-in page.
- [ ] API responses include `Cache-Control: no-store` and the security headers.
- [ ] The static SPA host sends a CSP that permits only the app, Zitadel, and
      the storage origin.
- [ ] `/auth/callback` and `/auth/silent-callback` serve `index.html`, and
      `/auth/silent-callback` can be framed by the app origin.
- [ ] SpiceDB and Floci are not reachable from the public hostname.
