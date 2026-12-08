resource "aws_sqs_queue" "image_dlq" {
  name                      = "${local.name_prefix}-image-dlq"
  message_retention_seconds = 1209600
  sqs_managed_sse_enabled   = true
}

resource "aws_sqs_queue" "video_dlq" {
  name                      = "${local.name_prefix}-video-dlq"
  message_retention_seconds = 1209600
  sqs_managed_sse_enabled   = true
}

resource "aws_sqs_queue" "image" {
  name                       = "${local.name_prefix}-image-queue"
  visibility_timeout_seconds = 60
  receive_wait_time_seconds  = 20
  message_retention_seconds  = 345600
  sqs_managed_sse_enabled    = true

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.image_dlq.arn
    maxReceiveCount     = 3
  })
}

resource "aws_sqs_queue" "video" {
  name                       = "${local.name_prefix}-video-queue"
  visibility_timeout_seconds = 900
  receive_wait_time_seconds  = 20
  message_retention_seconds  = 345600
  sqs_managed_sse_enabled    = true

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.video_dlq.arn
    maxReceiveCount     = 3
  })
}

data "aws_iam_policy_document" "image_queue" {
  statement {
    sid       = "AllowEventBridgeDelivery"
    effect    = "Allow"
    actions   = ["sqs:SendMessage"]
    resources = [aws_sqs_queue.image.arn]

    principals {
      type        = "Service"
      identifiers = ["events.amazonaws.com"]
    }

    condition {
      test     = "ArnEquals"
      variable = "aws:SourceArn"
      values   = [aws_cloudwatch_event_rule.image_uploaded.arn]
    }
  }
}

data "aws_iam_policy_document" "video_queue" {
  statement {
    sid       = "AllowEventBridgeDelivery"
    effect    = "Allow"
    actions   = ["sqs:SendMessage"]
    resources = [aws_sqs_queue.video.arn]

    principals {
      type        = "Service"
      identifiers = ["events.amazonaws.com"]
    }

    condition {
      test     = "ArnEquals"
      variable = "aws:SourceArn"
      values   = [aws_cloudwatch_event_rule.video_uploaded.arn]
    }
  }
}

resource "aws_sqs_queue_policy" "image" {
  queue_url = aws_sqs_queue.image.id
  policy    = data.aws_iam_policy_document.image_queue.json
}

resource "aws_sqs_queue_policy" "video" {
  queue_url = aws_sqs_queue.video.id
  policy    = data.aws_iam_policy_document.video_queue.json
}