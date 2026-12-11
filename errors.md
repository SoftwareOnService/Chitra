# Chitra Docker & Auth Troubleshooting Log

This file documents the issues encountered while wiring up end-to-end authentication, file uploads, and Docker Compose orchestration, along with their root causes and fixes.

---

## 1. OIDC Issuer Mismatch in Docker (`localhost:8081` vs `host.docker.internal:8081`)
- **Symptom**: `api` could not validate tokens issued to the browser, or `go-oidc` failed discovery/verification.
- **Cause**: The browser signs in at `http://localhost:8081`, so Zitadel sets `iss: "http://localhost:8081"` on tokens. Inside the `api` container, `localhost:8081` refers to the `api` container itself, while `http://host.docker.internal:8081` causes Zitadel to emit `issuer: "http://host.docker.internal:8081"` during discovery.
- **Fix**: Added `CHITRA_OIDC_DISCOVERY_URL` (`http://zitadel:8080`) in `internal/config/config.go` and `discoveryRoundTripper` in `internal/authn/oidc.go` so `api` sends discovery/JWKS requests to `zitadel:8080` while preserving `Host: localhost:8081` and validating `iss == http://localhost:8081`.

## 2. Zitadel Issuing Opaque Access Tokens
- **Symptom**: `api` rejected bearer tokens with `401 invalid bearer token`.
- **Cause**: Zitadel's `Chitra Web Local` OIDC app defaulted to `OIDC_TOKEN_TYPE_BEARER` (opaque tokens) rather than `OIDC_TOKEN_TYPE_JWT`.
- **Fix**: Updated the app's `oidc_config` in Zitadel to `accessTokenType: "OIDC_TOKEN_TYPE_JWT"`.

## 3. Missing `urn:zitadel:iam:org:id` Claim in Zitadel Access Tokens
- **Symptom**: `api` returned `401 invalid bearer token` (`ErrMissingClaims: sub/urn:zitadel:iam:org:id`).
- **Cause**: Zitadel v4.21.0 did not emit `urn:zitadel:iam:org:id` as a top-level string claim in the JWT access token; instead, the org ID was nested inside `urn:zitadel:iam:org:project:roles` and `urn:zitadel:iam:org:project:<project-id>:roles`.
- **Fix**: Added `zitadelOrgFromRoles` fallback in `internal/authn/oidc.go` when `urn:zitadel:iam:org:id` is absent and the roles claim identifies a single unambiguous org ID.

## 4. Google Sign-In `401: invalid_client` & External User Not Found
- **Symptom 1**: `Error 401: invalid_client — The OAuth client was not found.` on Google sign-in.
  - **Cause**: The Google OAuth Client ID and Client Secret were concatenated together in Zitadel's `clientId` field.
  - **Fix**: Separated `clientId` and `clientSecret` on the Zitadel Google IdP (`403461682635997191`).
- **Symptom 2**: `No account matching your external user was found and no new account can be created.`
  - **Cause**: The Zitadel Google IdP did not have `autoLinking` / `isAutoCreation` enabled, so manually created Gmail users were not automatically matched on Google sign-in.
  - **Fix**: Enabled `autoLinking: "AUTO_LINKING_OPTION_EMAIL"`, `isAutoCreation: true`, and `isAutoUpdate: true` on the Google IdP.
- **Symptom 3**: `Login not possible. The user is required to have at least one grant on the application. (APP-asb43)`
  - **Cause**: New Zitadel users need a project role grant on the `Chitra` project (`403180680390901765`) and SpiceDB root-folder access via `chitra-admin bootstrap-local`.

## 5. `web` Container Ignoring `VITE_*` Env Vars & Missing Audience Scope
- **Symptom**: Frontend ran in `development-header` mode inside Docker and sent `X-Chitra-Org-ID` / `X-Chitra-User-ID` instead of a bearer token, causing `401` from the OIDC API.
- **Cause**: `Dockerfile.web` baked `import.meta.env.VITE_*` at build time (ignoring `compose.yaml` `environment:` at runtime), and `web/src/lib/auth-config.ts` did not read `VITE_OIDC_AUDIENCE` to append the Zitadel audience scope.
- **Fix**: Added runtime `/config.js` generation via `web/docker-entrypoint-config.sh` + `runtimeEnv()` in `web/src/lib/auth-config.ts`, and automatically appended `urn:zitadel:iam:org:project:id:<audience>:aud urn:zitadel:iam:org:id` when `VITE_OIDC_AUDIENCE` is set.

## 6. Nginx Proxy Stripping `/api/` & Blocking Silent Renew
- **Symptom**: API requests via `http://localhost:5173/api/v1/...` hit `/v1/...` (404) and silent token renewal iframes were blocked.
- **Cause**: `web/nginx.conf` had `proxy_pass http://api:8080/;` (trailing slash strips `/api/`) and `X-Frame-Options DENY`.
- **Fix**: Changed to `proxy_pass http://api:8080;` (preserving `/api/v1/...`), added `/api/healthz` alias, disabled caching on `/config.js`, and changed `X-Frame-Options` to `SAMEORIGIN`.

## 7. Docker Compose YAML Syntax Error (`FLOCI_HOSTNAME`)
- **Symptom**: `docker compose` failed with `services.floci.environment.[0]: unexpected type map[string]interface {}`.
- **Cause**: `compose.yaml` had `- FLOCI_HOSTNAME: floci` (colon inside a YAML list item) instead of `- FLOCI_HOSTNAME=floci`.
- **Fix**: Changed to `- FLOCI_HOSTNAME=floci`.

## 8. File Upload Failing from Browser (`Presigned S3 URL`)
- **Symptom**: `POST /api/v1/assets/init-upload` succeeded, but browser `PUT` to S3 failed (`Storage upload failed. Check the Floci connection and S3 CORS settings.`).
- **Cause**: `api` used `AWS_ENDPOINT_URL=http://floci:4566` for both internal SDK calls and `S3Presign`, returning `http://floci:4566/...` URLs that the host browser cannot resolve.
- **Fix**: Added `CHITRA_S3_PRESIGN_ENDPOINT=http://localhost:4566` in `internal/config/config.go` and `internal/platform/awsclient/awsclient.go` so `S3Presign` signs browser-reachable URLs while `S3` uses `http://floci:4566` internally.

## 9. Floci Persistence, `authz-sync` Crashes & Stale `terraform.tfstate`
- **Symptom**: `chitra-authz-sync-1` exited with `ResourceNotFoundException: Requested resource not found`, and `terraform plan` hung refreshing non-existent resources.
- **Cause**: Floci mounted `floci-data:/app/data` without `FLOCI_STORAGE_PERSISTENT=true`, so container recreates wiped DynamoDB/S3/SQS while `infra/terraform/terraform.tfstate` retained stale state. Also `infra/terraform/variables.tf` rejected `http://floci:4566`.
- **Fix**: Set `FLOCI_STORAGE_PERSISTENT=true` in `compose.yaml`, allowed `floci` in `infra/terraform/variables.tf`, cleared stale `terraform.tfstate`, re-ran `terraform apply`, and updated `CHITRA_METADATA_STREAM_ARN` and queue URLs in `.env`.

## 10. Pre-existing Unit Test Failures Noted
- `internal/config` (`TestValidateRequiredFields/image_concurrency` & `video_concurrency`): `config.go` allows one concurrency to be `0` (`< 1 && < 1`), while `config_test.go` asserts each individually fails.
- `web/src/lib/api.test.ts` (`uses development identity headers only without a token`): when `web/.env.local` is present, Vitest loads it (enabling `OIDC_ENABLED`), causing `window.dispatchEvent` to fail in Node where `window` is `undefined`.
