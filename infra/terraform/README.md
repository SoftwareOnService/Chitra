# Chitra local infrastructure

This Terraform configuration is restricted to a loopback **Floci** endpoint. It uses only
Floci's fake `test` credentials and must never be applied to real AWS.

## Prerequisites

- Terraform 1.10+
- Docker or Podman
- Floci CLI
- AWS CLI for local verification

## Start Floci

```sh
floci aws start --detach
floci aws wait --timeout 2m
```

Floci state is ephemeral unless it was started with `--persist`. The current development
instance uses the default container and endpoint.

## Apply

```sh
cd infra/terraform
terraform init
terraform fmt -check
terraform validate
terraform plan
terraform apply
```

To avoid accidentally using a real AWS profile, do not add another provider configuration
or run this stack with different credentials.

## Verify

```sh
eval "$(floci aws env -o text)"
aws s3api head-bucket --bucket chitra-local-media-000000000000
aws dynamodb describe-table --table-name chitra-local-metadata \
  --query 'Table.{Status:TableStatus,Stream:LatestStreamArn,Indexes:GlobalSecondaryIndexes[].IndexName}'
aws sqs list-queues
aws events list-rules
```

In PowerShell, load the Floci environment with:

```powershell
floci aws env --shell powershell | Invoke-Expression
```

## Resources

- Private S3 media bucket with CORS, public-access block, and abandoned multipart cleanup
- DynamoDB single table (`PK`, `SK`), `GSI1`, sparse `GSI2`, TTL, and streams
- Sparse `GSI3` processing-lease index used by the expired-job reconciler
- DynamoDB checkpoint table for the authorization stream consumer
- Image/video processing queues with separate DLQs
- EventBridge rules routing S3 original-object events to the image/video queues

The EventBridge rules are restricted to `originals/*` so generated thumbnails and previews cannot retrigger processing.

## Authorization sync checkpointing

The `authz-sync` binary discovers the metadata table's latest stream ARN when
`CHITRA_METADATA_STREAM_ARN` is unset. It stores per-shard sequence numbers in the
`chitra-local-authz-sync-checkpoints` table and resumes from those checkpoints after restart.
Checkpoint keys include the stream ARN, shard leases use the `owner` attribute, and saves
are conditional on both ownership and non-regressing sequence numbers. Set
`CHITRA_AUTHZ_BACKFILL_ON_STARTUP=true` to reconcile all current folder/asset parents on
startup; this is enabled by default for local development.

## Known local emulation differences

- DynamoDB GSIs are immediately consistent in Floci; code must still tolerate eventual
  consistency in AWS.
- Floci retains only a bounded number of DynamoDB Stream records in memory unless configured
  otherwise. Do not let the authorization sync consumer fall behind during local testing.
- S3 and EventBridge event delivery must be exercised end to end before relying on it; use the
  integration tests rather than assuming resource creation proves event delivery.
- The `originals/*` EventBridge wildcard rules were verified against Floci: image events reach
  only the image queue, and generated `thumbnails/`/`previews/` objects do not retrigger jobs.