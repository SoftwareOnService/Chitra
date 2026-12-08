terraform {
  required_version = ">= 1.10.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region     = var.aws_region
  access_key = "test"
  secret_key = "test"

  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_requesting_account_id  = true
  s3_use_path_style           = true

  endpoints {
    dynamodb = var.aws_endpoint
    events   = var.aws_endpoint
    s3       = var.aws_endpoint
    sqs      = var.aws_endpoint
  }

  default_tags {
    tags = {
      Project     = "chitra"
      Environment = var.environment
      ManagedBy   = "terraform"
    }
  }
}