resource "random_id" "bucket_suffix" { byte_length = 4 }

locals {
  prefix = "${var.project_name}-${var.environment}-${random_id.bucket_suffix.hex}"
}

resource "aws_kms_key" "storage" {
  description             = "SSE-KMS key for ${var.project_name} artifacts and backups."
  enable_key_rotation     = true
  deletion_window_in_days = 30
  tags                    = { Name = "${var.project_name}-${var.environment}-storage", Module = "storage" }
}

resource "aws_s3_bucket" "artifacts" {
  bucket = "${local.prefix}-artifacts"
  tags   = { Name = "${local.prefix}-artifacts", Module = "storage", DataClass = "artifacts" }
}
resource "aws_s3_bucket" "backups" {
  bucket = "${local.prefix}-backups"
  tags   = { Name = "${local.prefix}-backups", Module = "storage", DataClass = "backups" }
}

resource "aws_s3_bucket_versioning" "buckets" {
  for_each = { artifacts = aws_s3_bucket.artifacts.id, backups = aws_s3_bucket.backups.id }
  bucket   = each.value
  versioning_configuration { status = "Enabled" }
}

resource "aws_s3_bucket_public_access_block" "buckets" {
  for_each                = { artifacts = aws_s3_bucket.artifacts.id, backups = aws_s3_bucket.backups.id }
  bucket                  = each.value
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_server_side_encryption_configuration" "buckets" {
  for_each = { artifacts = aws_s3_bucket.artifacts.id, backups = aws_s3_bucket.backups.id }
  bucket   = each.value
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm     = "aws:kms"
      kms_master_key_id = aws_kms_key.storage.arn
    }
    bucket_key_enabled = true
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "backups" {
  bucket = aws_s3_bucket.backups.id
  rule {
    id     = "expire-old-backup-versions"
    status = "Enabled"
    filter { prefix = "" }
    noncurrent_version_expiration { noncurrent_days = 30 }
  }
}
resource "aws_s3_bucket_lifecycle_configuration" "artifacts" {
  bucket = aws_s3_bucket.artifacts.id
  rule {
    id     = "expire-old-artifact-versions"
    status = "Enabled"
    filter { prefix = "" }
    noncurrent_version_expiration { noncurrent_days = 90 }
  }
}
