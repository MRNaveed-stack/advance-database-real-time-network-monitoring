locals {
  name            = "${var.project_name}-${var.environment}"
  ami             = var.ami_id
  volume_id_token = replace(aws_ebs_volume.mongo_data.id, "-", "")
  user_data = replace(
    replace(
      replace(
        replace(
          replace(file(var.user_data_template), "@@AWS_REGION@@", var.region),
          "@@PARAMETER_PATH@@", var.parameter_path
        ),
        "@@VOLUME_ID@@", local.volume_id_token
      ),
      "@@BACKUPS_BUCKET@@", var.backups_bucket_name
    ),
    "@@STORAGE_KMS_KEY_ARN@@", var.storage_kms_key_arn
  )
}

resource "aws_ebs_volume" "mongo_data" {
  availability_zone = var.availability_zone
  size              = var.data_volume_size
  type              = "gp3"
  encrypted         = true
  kms_key_id        = var.storage_kms_key_arn
  tags              = { Name = "${local.name}-mongo-data", Module = "compute_mongo", Role = "mongo-data" }
}

resource "aws_instance" "mongo" {
  ami                         = local.ami
  instance_type               = var.instance_type
  subnet_id                   = var.private_subnet_id
  vpc_security_group_ids      = [var.security_group_id]
  iam_instance_profile        = var.instance_profile_name
  associate_public_ip_address = false
  user_data                   = local.user_data
  user_data_replace_on_change = false

  root_block_device {
    volume_type           = "gp3"
    volume_size           = var.root_volume_size
    encrypted             = true
    kms_key_id            = var.storage_kms_key_arn
    delete_on_termination = true
  }

  metadata_options {
    http_tokens = "required"
  }

  tags = { Name = "${local.name}-mongo-01", Module = "compute_mongo", Role = "mongo", ImageRole = "Ubuntu 24.04 LTS ARM64" }
}

resource "aws_volume_attachment" "mongo_data" {
  device_name = "/dev/sdf"
  volume_id   = aws_ebs_volume.mongo_data.id
  instance_id = aws_instance.mongo.id
}
