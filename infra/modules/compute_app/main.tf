locals {
  name = "${var.project_name}-${var.environment}"
  ami  = var.ami_id
  user_data = replace(
    replace(
      replace(file(var.user_data_template), "@@AWS_REGION@@", var.region),
      "@@PARAMETER_PATH@@", var.parameter_path
    ),
    "@@MONGO_PRIVATE_IP@@", var.mongo_private_ip
  )
}

resource "aws_instance" "app" {
  ami                         = local.ami
  instance_type               = var.instance_type
  subnet_id                   = var.public_subnet_id
  vpc_security_group_ids      = [var.security_group_id]
  iam_instance_profile        = var.instance_profile_name
  associate_public_ip_address = false
  user_data                   = local.user_data
  user_data_replace_on_change = true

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

  tags = { Name = "${local.name}-app-01", Module = "compute_app", Role = "app", ImageRole = "Ubuntu 24.04 LTS ARM64" }
}

resource "aws_eip" "app" {
  domain   = "vpc"
  instance = aws_instance.app.id
  tags     = { Name = "${local.name}-app-eip", Module = "compute_app", Role = "app" }
}
