locals {
  name = "${var.project_name}-${var.environment}"
  ami  = var.ami_id
  monitored = {
    "kali-01"  = "Kali Linux role; Ubuntu fallback"
    "linux-01" = "Ubuntu monitored Linux"
    "linux-02" = "Ubuntu monitored Linux"
  }
  agent_user_data = {
    for id, image_role in local.monitored : id => replace(
      replace(
        replace(
          replace(file(var.user_data_template), "@@AWS_REGION@@", var.region),
          "@@PARAMETER_PATH@@", var.parameter_path
        ),
        "@@DEVICE_ID@@", id
      ),
      "@@DEVICE_NAME@@", id
    )
  }
  simulator_user_data = replace(
    replace(
      replace(file(var.simulator_user_data_template), "@@AWS_REGION@@", var.region),
      "@@PARAMETER_PATH@@", var.parameter_path
    ),
    "@@DEVICE_ID@@", "sim-01"
  )
}

resource "aws_instance" "agents" {
  for_each                    = local.monitored
  ami                         = local.ami
  instance_type               = var.instance_type
  subnet_id                   = var.private_subnet_id
  vpc_security_group_ids      = [var.agents_security_group_id]
  iam_instance_profile        = var.instance_profile_names[each.key]
  associate_public_ip_address = false
  user_data                   = local.agent_user_data[each.key]
  user_data_replace_on_change = true

  root_block_device {
    volume_type           = "gp3"
    volume_size           = var.root_volume_size
    encrypted             = true
    kms_key_id            = var.storage_kms_key_arn
    delete_on_termination = true
  }
  metadata_options { http_tokens = "required" }
  tags = { Name = "${local.name}-${each.key}", Module = "compute_agents", Role = "agent", ImageRole = each.value }
}

resource "aws_instance" "simulator" {
  ami                         = local.ami
  instance_type               = var.instance_type
  subnet_id                   = var.private_subnet_id
  vpc_security_group_ids      = [var.sim_security_group_id]
  iam_instance_profile        = var.instance_profile_names["sim-01"]
  associate_public_ip_address = false
  user_data                   = local.simulator_user_data
  user_data_replace_on_change = true

  root_block_device {
    volume_type           = "gp3"
    volume_size           = var.root_volume_size
    encrypted             = true
    kms_key_id            = var.storage_kms_key_arn
    delete_on_termination = true
  }
  metadata_options { http_tokens = "required" }
  tags = { Name = "${local.name}-sim-01", Module = "compute_agents", Role = "simulator", ImageRole = "Ubuntu 24.04 LTS ARM64" }
}
