output "aws_endpoint" {
  description = "Local Floci endpoint used by Terraform."
  value       = var.aws_endpoint
}

output "media_bucket" {
  description = "Private S3 bucket for originals and generated derivatives."
  value       = aws_s3_bucket.media.bucket
}

output "metadata_table" {
  description = "DynamoDB single-table metadata store."
  value       = aws_dynamodb_table.metadata.name
}

output "metadata_stream_arn" {
  description = "DynamoDB Stream consumed by the authorization sync and future search indexer."
  value       = aws_dynamodb_table.metadata.stream_arn
}

output "authz_sync_checkpoint_table" {
  description = "DynamoDB table storing authorization stream shard checkpoints."
  value       = aws_dynamodb_table.authz_sync_checkpoints.name
}

output "image_queue_url" {
  description = "SQS queue for image processing jobs."
  value       = aws_sqs_queue.image.url
}

output "video_queue_url" {
  description = "SQS queue for video processing jobs."
  value       = aws_sqs_queue.video.url
}

output "image_dlq_url" {
  description = "Dead-letter queue for failed image jobs."
  value       = aws_sqs_queue.image_dlq.url
}

output "video_dlq_url" {
  description = "Dead-letter queue for failed video jobs."
  value       = aws_sqs_queue.video_dlq.url
}