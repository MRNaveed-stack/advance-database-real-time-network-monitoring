output "parameter_path" { value = local.parameter_path }
output "kms_key_arn" { value = aws_kms_key.secrets.arn }
output "secret_parameter_names" {
  value = concat(
    [for parameter in aws_ssm_parameter.generated : parameter.name],
    [for parameter in aws_ssm_parameter.seed_admin_email : parameter.name],
    [for parameter in aws_ssm_parameter.ingest_tokens : parameter.name]
  )
}
