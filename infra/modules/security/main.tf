locals {
  name = "${var.project_name}-${var.environment}"
  roles = {
    app = {
      permissions     = ["artifacts-read", "backups-write"]
      parameter_paths = ["mongo/app-password", "mongo/tls/ca-cert", "auth/jwt-signing-key", "users/seed-admin-password", "users/seed-admin-email", "ingest/kali-01", "ingest/linux-01", "ingest/linux-02", "ingest/sim-01"]
    }
    mongo = {
      permissions     = ["backups-write"]
      parameter_paths = ["mongo/admin-password", "mongo/app-password", "mongo/backup-password", "mongo/readonly-password", "mongo/replica-keyfile", "mongo/tls/ca-cert", "mongo/tls/server-cert", "mongo/tls/server-key", "users/seed-admin-password", "users/seed-admin-email"]
    }
    kali-01 = {
      permissions     = ["artifacts-read"]
      parameter_paths = ["ingest/kali-01"]
    }
    linux-01 = {
      permissions     = ["artifacts-read"]
      parameter_paths = ["ingest/linux-01"]
    }
    linux-02 = {
      permissions     = ["artifacts-read"]
      parameter_paths = ["ingest/linux-02"]
    }
    sim-01 = {
      permissions     = ["artifacts-read"]
      parameter_paths = ["ingest/sim-01"]
    }
  }
}

resource "aws_security_group" "app" {
  name        = "${local.name}-app"
  description = "Public TLS application host."
  vpc_id      = var.vpc_id
  ingress {
    description = "HTTP redirect and ACME challenge."
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }
  ingress {
    description = "HTTPS dashboard and API."
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${local.name}-app", Module = "security", Role = "app" }
}
resource "aws_security_group" "mongo" {
  name        = "${local.name}-mongo"
  description = "Private MongoDB ingress only from the application host."
  vpc_id      = var.vpc_id
  ingress {
    description     = "MongoDB from app security group only."
    from_port       = 27017
    to_port         = 27017
    protocol        = "tcp"
    security_groups = [aws_security_group.app.id]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${local.name}-mongo", Module = "security", Role = "mongo" }
}
resource "aws_security_group" "agents" {
  name        = "${local.name}-agents"
  description = "No inbound access; agents send outbound HTTPS telemetry."
  vpc_id      = var.vpc_id
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${local.name}-agents", Module = "security", Role = "agents" }
}
resource "aws_security_group" "sim" {
  name        = "${local.name}-sim"
  description = "No inbound access; simulator sends outbound HTTPS telemetry."
  vpc_id      = var.vpc_id
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${local.name}-sim", Module = "security", Role = "sim" }
}

data "aws_iam_policy_document" "ec2_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}
resource "aws_iam_role" "instance" {
  for_each           = local.roles
  name               = "${local.name}-${each.key}"
  assume_role_policy = data.aws_iam_policy_document.ec2_assume.json
  tags               = { Name = "${local.name}-${each.key}", Module = "security", Role = each.key }
}
resource "aws_iam_instance_profile" "instance" {
  for_each = aws_iam_role.instance
  name     = "${local.name}-${each.key}"
  role     = each.value.name
  tags     = { Project = var.project_name, Environment = var.environment, ManagedBy = "terraform", Module = "security" }
}
resource "aws_iam_role_policy_attachment" "ssm" {
  for_each   = aws_iam_role.instance
  role       = each.value.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}
data "aws_iam_policy_document" "runtime" {
  for_each = aws_iam_role.instance
  statement {
    sid       = "ReadOnlyAssignedProjectParameters"
    actions   = ["ssm:GetParameter", "ssm:GetParameters", "ssm:GetParametersByPath"]
    resources = [for path in local.roles[each.key].parameter_paths : "arn:aws:ssm:*:*:parameter${var.parameter_path}/${path}"]
  }
  statement {
    sid       = "DecryptAssignedParameters"
    actions   = ["kms:Decrypt", "kms:DescribeKey"]
    resources = [var.secrets_kms_key_arn]
  }
  dynamic "statement" {
    for_each = contains(local.roles[each.key].permissions, "artifacts-read") ? [1] : []
    content {
      sid       = "ReadBuildArtifacts"
      actions   = ["s3:GetObject"]
      resources = ["${var.artifacts_bucket_arn}/*"]
    }
  }
  dynamic "statement" {
    for_each = contains(local.roles[each.key].permissions, "backups-write") ? [1] : []
    content {
      sid       = "WriteBackups"
      actions   = ["s3:PutObject", "s3:AbortMultipartUpload"]
      resources = ["${var.backups_bucket_arn}/*"]
    }
  }
  dynamic "statement" {
    for_each = contains(local.roles[each.key].permissions, "backups-write") ? [1] : []
    content {
      sid       = "ListBackupBucket"
      actions   = ["s3:ListBucket"]
      resources = [var.backups_bucket_arn]
    }
  }
  dynamic "statement" {
    for_each = contains(local.roles[each.key].permissions, "artifacts-read") || contains(local.roles[each.key].permissions, "backups-write") ? [1] : []
    content {
      sid       = "UseEncryptedProjectBuckets"
      actions   = ["kms:Decrypt", "kms:Encrypt", "kms:GenerateDataKey", "kms:DescribeKey"]
      resources = [var.storage_kms_key_arn]
    }
  }
}
resource "aws_iam_role_policy" "runtime" {
  for_each = aws_iam_role.instance
  name     = "${local.name}-${each.key}-runtime"
  role     = each.value.id
  policy   = data.aws_iam_policy_document.runtime[each.key].json
}
