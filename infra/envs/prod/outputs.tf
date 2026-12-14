output "region" {
  description = "Selected AWS region."
  value       = var.aws_region
}

output "vpc_id" {
  description = "Project VPC ID."
  value       = module.network.vpc_id
}

output "public_subnet_id" {
  description = "Public subnet ID."
  value       = module.network.public_subnet_id
}

output "private_subnet_id" {
  description = "Private subnet ID."
  value       = module.network.private_subnet_id
}

output "artifacts_bucket_name" {
  description = "Private versioned artifact bucket."
  value       = module.storage.artifacts_bucket_name
}

output "backups_bucket_name" {
  description = "Private versioned backup bucket."
  value       = module.storage.backups_bucket_name
}

output "parameter_path" {
  description = "Prefix for generated SecureString parameters."
  value       = module.secrets.parameter_path
}

output "kms_key_arn" {
  description = "KMS key ARN used for SSM secrets and encrypted volumes."
  value       = module.secrets.kms_key_arn
}

output "security_group_ids" {
  description = "Security group IDs prepared for later compute resources."
  value       = module.security.security_group_ids
}

output "instance_profile_names" {
  description = "Least-privilege instance profile names prepared for later compute resources."
  value       = module.security.instance_profile_names
}

output "budget_alerts_enabled" {
  description = "Whether the budget email notifications are configured."
  value       = module.budget.enabled
}

output "dashboard_url" {
  description = "HTTPS dashboard endpoint provided by Caddy."
  value       = module.dns_tls.dashboard_url
}

output "dashboard_hostname" {
  description = "DNS hostname for app-01; sslip.io is used when no domain was selected."
  value       = module.dns_tls.hostname
}

output "app_public_ip" {
  description = "Elastic IP associated with app-01."
  value       = module.compute_app.public_ip
}

output "instance_ids" {
  description = "Instance IDs used by the SSM deploy workflow."
  value = merge(
    { "app-01" = module.compute_app.instance_id, "mongo-01" = module.compute_mongo.instance_id },
    module.compute_agents.instance_ids
  )
}

output "mongo_private_ip" {
  description = "Private address for MongoDB and SSM port forwarding."
  value       = module.compute_mongo.private_ip
}

output "kali_ami_id" {
  description = "Most recent Canonical Ubuntu 24.04 ARM64 AMI used for the kali-01 fallback role."
  value       = module.compute_agents.ami_id
}

output "dns_mode" {
  description = "DNS selection for the dashboard."
  value       = module.dns_tls.dns_mode
}
