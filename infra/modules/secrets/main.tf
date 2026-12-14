locals {
  parameter_path = "/${var.project_name}/${var.environment}"
  device_ids     = toset(["kali-01", "linux-01", "linux-02", "sim-01"])
}

resource "aws_kms_key" "secrets" {
  description             = "Encryption for ${var.project_name}/${var.environment} SSM secrets and encrypted volumes."
  enable_key_rotation     = true
  deletion_window_in_days = 30
  tags                    = { Name = "${var.project_name}-${var.environment}-secrets", Module = "secrets" }
}

resource "aws_kms_alias" "secrets" {
  name          = "alias/${var.project_name}-${var.environment}-secrets"
  target_key_id = aws_kms_key.secrets.key_id
}

resource "random_password" "mongo_admin" {
  length  = 40
  special = false
}
resource "random_password" "mongo_app" {
  length  = 40
  special = false
}
resource "random_password" "mongo_backup" {
  length  = 40
  special = false
}
resource "random_password" "mongo_readonly" {
  length  = 40
  special = false
}
resource "random_password" "mongo_replica_key" {
  length  = 768
  special = false
}
resource "random_password" "jwt" {
  length  = 64
  special = false
}
resource "random_password" "seed_admin" {
  length  = 32
  special = false
}
resource "random_password" "ingest_tokens" {
  for_each = local.device_ids
  length   = 40
  special  = false
}

resource "tls_private_key" "mongo_ca" {
  algorithm = "RSA"
  rsa_bits  = 2048
}
resource "tls_self_signed_cert" "mongo_ca" {
  private_key_pem       = tls_private_key.mongo_ca.private_key_pem
  validity_period_hours = 87600
  is_ca_certificate     = true
  allowed_uses          = ["cert_signing", "crl_signing", "digital_signature"]
  subject { common_name = "${var.project_name}-${var.environment}-mongo-ca" }
}
resource "tls_private_key" "mongo_server" {
  algorithm = "RSA"
  rsa_bits  = 2048
}
resource "tls_locally_signed_cert" "mongo_server" {
  cert_request_pem      = tls_cert_request.mongo_server.cert_request_pem
  ca_private_key_pem    = tls_private_key.mongo_ca.private_key_pem
  ca_cert_pem           = tls_self_signed_cert.mongo_ca.cert_pem
  validity_period_hours = 8760
  allowed_uses          = ["key_encipherment", "digital_signature", "server_auth"]
}
resource "tls_cert_request" "mongo_server" {
  private_key_pem = tls_private_key.mongo_server.private_key_pem
  subject { common_name = "mongo-01" }
  dns_names = ["mongo-01", "mongo-01.${var.project_name}.internal"]
}

locals {
  secret_values = {
    "mongo/admin-password"      = random_password.mongo_admin.result
    "mongo/app-password"        = random_password.mongo_app.result
    "mongo/backup-password"     = random_password.mongo_backup.result
    "mongo/readonly-password"   = random_password.mongo_readonly.result
    "mongo/replica-keyfile"     = random_password.mongo_replica_key.result
    "auth/jwt-signing-key"      = random_password.jwt.result
    "users/seed-admin-password" = random_password.seed_admin.result
    "mongo/tls/ca-cert"         = tls_self_signed_cert.mongo_ca.cert_pem
    "mongo/tls/ca-key"          = tls_private_key.mongo_ca.private_key_pem
    "mongo/tls/server-cert"     = tls_locally_signed_cert.mongo_server.cert_pem
    "mongo/tls/server-key"      = tls_private_key.mongo_server.private_key_pem
  }
}

resource "aws_ssm_parameter" "generated" {
  for_each = toset([
    "mongo/admin-password",
    "mongo/app-password",
    "mongo/backup-password",
    "mongo/readonly-password",
    "mongo/replica-keyfile",
    "auth/jwt-signing-key",
    "users/seed-admin-password",
    "mongo/tls/ca-cert",
    "mongo/tls/ca-key",
    "mongo/tls/server-cert",
    "mongo/tls/server-key"
  ])
  name   = "${local.parameter_path}/${each.key}"
  type   = "SecureString"
  key_id = aws_kms_key.secrets.arn
  value  = local.secret_values[each.key]
  tags   = { Project = var.project_name, Environment = var.environment, ManagedBy = "terraform", Module = "secrets" }
}

resource "aws_ssm_parameter" "seed_admin_email" {
  count = var.admin_email == "" ? 0 : 1
  name  = "${local.parameter_path}/users/seed-admin-email"
  type  = "String"
  value = var.admin_email
  tags  = { Project = var.project_name, Environment = var.environment, ManagedBy = "terraform", Module = "secrets" }
}

resource "aws_ssm_parameter" "ingest_tokens" {
  for_each = random_password.ingest_tokens
  name     = "${local.parameter_path}/ingest/${each.key}"
  type     = "SecureString"
  key_id   = aws_kms_key.secrets.arn
  value    = each.value.result
  tags     = { Project = var.project_name, Environment = var.environment, ManagedBy = "terraform", Module = "secrets" }
}



