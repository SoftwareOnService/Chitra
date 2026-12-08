resource "aws_dynamodb_table" "authz_sync_checkpoints" {
  name         = "${local.name_prefix}-authz-sync-checkpoints"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "shard_id"

  attribute {
    name = "shard_id"
    type = "S"
  }

  tags = {
    Purpose = "authorization-sync-checkpoints"
  }
}