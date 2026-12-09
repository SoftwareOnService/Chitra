# Chitra

Chitra is a multi-tenant digital asset management platform for high-resolution photos and videos. This repository contains the Go control plane, media workers, SpiceDB authorization model, and Terraform-managed AWS infrastructure.

## Current implementation

- Direct-to-S3 single and multipart uploads with short-lived presigned URLs
- DynamoDB single-table metadata, sparse job index, TTL, and streams
- EventBridge routing to isolated image/video SQS queues with DLQs
- Image worker: 600px watermarked WebP thumbnails
- Video worker: 720p H.264/AAC MP4 with fast-start and WebP poster frame
- SpiceDB schema for users, teams, nested folders, and asset permissions
- DynamoDB Streams authorization sync with shard checkpoints and per-shard leases
- Startup authorization backfill for resources outside the retained stream window
- Expired-lease reconciler using the sparse GSI3 processing-lease index
- Attempt-scoped derivative keys so stale workers cannot overwrite winning output
- Org-scoped SpiceDB object IDs for tenant isolation
- Local development authentication headers, Zitadel OIDC sign-in, and a root-folder bootstrap command
- Vite + React + TypeScript frontend with shadcn/ui and Base UI
- Responsive asset library with direct uploads, previews, downloads, and moves
- Terraform configuration restricted to a loopback Floci endpoint

Authentication is provided by Zitadel over OIDC: the React app uses PKCE, and the Go API validates JWT signature, issuer, audience, expiry, and org claims. Local development can use trusted identity headers; staging and production require OIDC. See [docs/authentication.md](docs/authentication.md) for Zitadel, Google, and Cloudflare Tunnel setup.

## Prerequisites

- Go 1.27+
- Node.js 22.12+ and npm
- Terraform 1.10+
- Docker or Podman
- Floci CLI
- AWS CLI
- FFmpeg and FFprobe on `PATH`
- SpiceDB container image `authzed/spicedb:v1.57.1`

## Local setup

### 1. Start Floci

```sh
floci aws start --detach
floci aws wait --timeout 2m
```

Floci state is ephemeral unless started with `--persist`. The Terraform configuration refuses non-loopback endpoints and uses only fake `test` credentials.

### 2. Start SpiceDB

```sh
docker run -d --name chitra-spicedb \
  -p 127.0.0.1:50051:50051 \
  authzed/spicedb:v1.57.1 \
  serve --grpc-preshared-key chitra-local-key \
  --telemetry-endpoint "" --skip-release-check
```

If the container already exists, use `docker start chitra-spicedb`.

### 3. Provision local AWS resources

```sh
cd infra/terraform
terraform init
terraform apply
cd ../..
```

### 4. Bootstrap authorization

```sh
go run ./cmd/chitra-admin bootstrap-local
```

This writes `authz/schema.zed`, creates the root folder, and grants the local user editor access. Defaults:

- Org: `local-org`
- User: `local-user`
- Root folder: `01ARZ3NDEKTSV4RRFFQ69G5FAV`

### 5. Run the services

In separate terminals:

```sh
go run ./cmd/authz-sync
go run ./cmd/api
go run ./cmd/worker --media-type image
go run ./cmd/worker --media-type video
```

Or build and run the binaries:

```sh
go build -o bin/api ./cmd/api
go build -o bin/authz-sync ./cmd/authz-sync
go build -o bin/worker ./cmd/worker
./bin/api
./bin/authz-sync
./bin/worker --media-type image
./bin/worker --media-type video
```

### 6. Run the frontend

```sh
cd web
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies API requests to `localhost:8080`. The local S3 CORS configuration allows both `localhost:5173` and `127.0.0.1:5173` for direct uploads.

See `web/README.md` for environment settings and frontend features.

### 7. Exercise the API

Local requests use development identity headers:

```sh
ORG=local-org
USER=local-user
ROOT=01ARZ3NDEKTSV4RRFFQ69G5FAV

curl -X POST http://localhost:8080/api/v1/folders \
  -H "Content-Type: application/json" \
  -H "X-Chitra-Org-ID: $ORG" \
  -H "X-Chitra-User-ID: $USER" \
  -d "{\"parent_folder_id\":\"$ROOT\",\"name\":\"Campaign\"}"
```

The response contains the new folder ID. Use it to initialize an upload:

```sh
curl -X POST http://localhost:8080/api/v1/assets/init-upload \
  -H "Content-Type: application/json" \
  -H "X-Chitra-Org-ID: $ORG" \
  -H "X-Chitra-User-ID: $USER" \
  -d '{
    "folder_id":"<folder-id>",
    "filename":"photo.jpg",
    "content_type":"image/jpeg",
    "size_bytes":123456
  }'
```

Upload bytes directly to the returned S3 URL with the returned method and headers, then call:

```sh
curl -X POST http://localhost:8080/api/v1/assets/<asset-id>/complete-upload \
  -H "Content-Type: application/json" \
  -H "X-Chitra-Org-ID: $ORG" \
  -H "X-Chitra-User-ID: $USER" \
  -d '{}'
```

For multipart uploads, send the returned part URLs and submit their ETags:

```json
{
  "parts": [
    {"part_number": 1, "etag": "..."},
    {"part_number": 2, "etag": "..."}
  ]
}
```

Poll `GET /api/v1/assets/<asset-id>` until `status` is `READY`, then request `GET /api/v1/assets/<asset-id>/url?variant=preview` or `?variant=original`.

A 409 response with `authorization is synchronizing; retry shortly` is transient and safe to retry.

## Tests

```sh
gofmt -w .
go test ./...
go vet ./...

cd web
npm run test
npm run lint
npm run build
```

## Project layout

```text
cmd/
  api/            Echo control-plane server
  worker/         Image/video SQS worker
  authz-sync/     DynamoDB Streams to SpiceDB consumer
  chitra-admin/   Local schema and root-folder bootstrap
internal/
  authz/          SpiceDB client and relationship validation
  authzsync/      Stream consumer, checkpoints, image conversion
  config/         Environment configuration and guardrails
  domain/         Single-table entities and media helpers
  httpapi/        Routes, authentication, authorization, handlers
  media/          FFmpeg/FFprobe processing and magic-byte checks
  platform/       AWS client construction
  repository/     DynamoDB single-table repository
  storage/        S3 presigning, multipart, and object verification
  worker/         SQS polling, leases, heartbeats, and job lifecycle
infra/terraform/  Floci-only local AWS infrastructure
web/              Vite, React, Tailwind, shadcn/ui, and Base UI frontend
authz/schema.zed  SpiceDB authorization model
```

## Security notes

- Development identity headers are accepted only in `local`/`development` mode.
- Staging and production require `CHITRA_AUTH_MODE=oidc`; the API derives the org from the verified token and ignores client-supplied identity headers.
- OIDC tokens are validated against the provider's JWKS for signature, issuer, audience, expiry, and not-before.
- The API enforces JSON body limits, request timeouts, security headers, `Cache-Control: no-store`, and per-IP rate limits.
- Behind Cloudflare Tunnel, set `CHITRA_TRUST_PROXY_HEADERS=true` and keep the API bound to loopback so `CF-Connecting-IP` cannot be spoofed.
- Serve the SPA and API from the same origin, or add an explicit CORS allow-list. Set a CSP on the static SPA host; the API's CSP does not cover it.
- SpiceDB and Floci are bound to loopback and must never be exposed through the tunnel.
- Local AWS clients use fake `test` credentials and refuse non-loopback endpoints.
- Original downloads use `download_original`; previews use `view_preview`.
- Authorization checks use fully consistent SpiceDB reads to avoid stale parent/team permissions.
- Authorization checkpoints are namespaced by stream ARN and guarded by per-shard leases with non-regressing sequence updates.
- Startup backfill reconciles current folder/asset parents and repairs missing relationships outside stream retention.
- Workers validate object size and file signatures before invoking FFmpeg.
- The S3 bucket blocks public access; clients only receive short-lived signed URLs.

## Known local-emulation differences

- Floci DynamoDB GSIs are immediately consistent; production code must tolerate eventual consistency.
- Floci retains a bounded in-memory DynamoDB Stream. Keep the authz-sync consumer running during tests.
- FFmpeg is used for both image and video processing. libvips can replace the image path later for lower memory usage.