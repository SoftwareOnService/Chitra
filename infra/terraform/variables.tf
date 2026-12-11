variable "project" {
  description = "Project name used in resource names and tags."
  type        = string
  default     = "chitra"
}

variable "environment" {
  description = "Deployment environment name."
  type        = string
  default     = "local"
}

variable "aws_region" {
  description = "AWS region emulated by Floci."
  type        = string
  default     = "us-east-1"
}

variable "aws_endpoint" {
  description = "Floci AWS endpoint. Never point local development at public AWS."
  type        = string
  default     = "http://localhost:4566"

  validation {
    condition     = can(regex("^https?://(localhost|127\\.0\\.0\\.1|localhost\\.floci\\.io|floci)(:\\d+)?$", var.aws_endpoint))
    error_message = "Only a local Floci endpoint is allowed for this local configuration."
  }
}

variable "account_id" {
  description = "Floci's default AWS account ID."
  type        = string
  default     = "000000000000"
}

variable "cors_allowed_origins" {
  description = "Browser origins allowed to upload to and download from the media bucket."
  type        = list(string)
  default = [
    "http://localhost:3000",
    "http://localhost:5173",
    "http://127.0.0.1:5173",
  ]
}

variable "image_extensions" {
  description = "Lowercase original-object suffixes routed to the image queue."
  type        = list(string)
  default = [
    ".avif", ".gif", ".heic", ".heif", ".jpeg", ".jpg",
    ".png", ".tif", ".tiff", ".webp"
  ]
}

variable "video_extensions" {
  description = "Lowercase original-object suffixes routed to the video queue."
  type        = list(string)
  default = [
    ".avi", ".m4v", ".mkv", ".mov", ".mp4", ".mxf",
    ".prores", ".webm"
  ]
}

locals {
  name_prefix = "${var.project}-${var.environment}"
  bucket_name = "${local.name_prefix}-media-${var.account_id}"
}