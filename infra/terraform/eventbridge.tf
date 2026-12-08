resource "aws_cloudwatch_event_rule" "image_uploaded" {
  name        = "${local.name_prefix}-image-original-uploaded"
  description = "Routes newly uploaded photo originals to the image processing queue."

  event_pattern = jsonencode({
    source        = ["aws.s3"]
    "detail-type" = ["Object Created"]
    detail = {
      bucket = {
        name = [aws_s3_bucket.media.bucket]
      }
      object = {
        key = [
          for extension in var.image_extensions :
          { wildcard = "originals/*${extension}" }
        ]
      }
    }
  })
}

resource "aws_cloudwatch_event_rule" "video_uploaded" {
  name        = "${local.name_prefix}-video-original-uploaded"
  description = "Routes newly uploaded video originals to the video processing queue."

  event_pattern = jsonencode({
    source        = ["aws.s3"]
    "detail-type" = ["Object Created"]
    detail = {
      bucket = {
        name = [aws_s3_bucket.media.bucket]
      }
      object = {
        key = [
          for extension in var.video_extensions :
          { wildcard = "originals/*${extension}" }
        ]
      }
    }
  })
}

resource "aws_cloudwatch_event_target" "image_queue" {
  rule = aws_cloudwatch_event_rule.image_uploaded.name
  arn  = aws_sqs_queue.image.arn

  depends_on = [aws_sqs_queue_policy.image]
}

resource "aws_cloudwatch_event_target" "video_queue" {
  rule = aws_cloudwatch_event_rule.video_uploaded.name
  arn  = aws_sqs_queue.video.arn

  depends_on = [aws_sqs_queue_policy.video]
}