output "artifacts_bucket_name" { value = aws_s3_bucket.artifacts.bucket }
output "artifacts_bucket_arn" { value = aws_s3_bucket.artifacts.arn }
output "backups_bucket_name" { value = aws_s3_bucket.backups.bucket }
output "backups_bucket_arn" { value = aws_s3_bucket.backups.arn }
output "kms_key_arn" { value = aws_kms_key.storage.arn }
