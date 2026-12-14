data "aws_ami" "ubuntu_2404_arm64" {
  most_recent = true
  owners      = ["099720109477"] # Canonical

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-arm64-server-*"]
  }
  filter {
    name   = "architecture"
    values = ["arm64"]
  }
  filter {
    name   = "virtualization-type"
    values = ["hvm"]
  }
  filter {
    name   = "root-device-type"
    values = ["ebs"]
  }
}

data "aws_ami" "amazon_linux_2023_arm64" {
  most_recent = true
  owners      = ["137112412989"] # Amazon

  filter {
    name   = "name"
    values = ["al2023-ami-2023.*-kernel-*-arm64"]
  }
  filter {
    name   = "architecture"
    values = ["arm64"]
  }
  filter {
    name   = "virtualization-type"
    values = ["hvm"]
  }
  filter {
    name   = "root-device-type"
    values = ["ebs"]
  }
}

module "storage" {
  source       = "../../modules/storage"
  project_name = var.project_name
  environment  = var.environment
}

module "network" {
  source            = "../../modules/network"
  project_name      = var.project_name
  environment       = var.environment
  vpc_cidr          = var.vpc_cidr
  nat_instance_type = var.nat_instance_type
  nat_ami_id        = data.aws_ami.amazon_linux_2023_arm64.id
  availability_zone = var.availability_zone
}

module "secrets" {
  source       = "../../modules/secrets"
  project_name = var.project_name
  environment  = var.environment
  admin_email  = var.admin_email
}

module "security" {
  source               = "../../modules/security"
  project_name         = var.project_name
  environment          = var.environment
  vpc_id               = module.network.vpc_id
  app_subnet_cidr      = module.network.public_subnet_cidr
  private_subnet_cidr  = module.network.private_subnet_cidr
  artifacts_bucket_arn = module.storage.artifacts_bucket_arn
  backups_bucket_arn   = module.storage.backups_bucket_arn
  parameter_path       = module.secrets.parameter_path
  secrets_kms_key_arn  = module.secrets.kms_key_arn
  storage_kms_key_arn  = module.storage.kms_key_arn
}

module "budget" {
  source           = "../../modules/budget"
  project_name     = var.project_name
  environment      = var.environment
  admin_email      = var.admin_email
  budget_limit_usd = var.budget_limit_usd
}

module "compute_mongo" {
  source                = "../../modules/compute_mongo"
  ami_id                = data.aws_ami.ubuntu_2404_arm64.id
  project_name          = var.project_name
  environment           = var.environment
  region                = var.aws_region
  availability_zone     = var.availability_zone
  instance_type         = var.mongo_instance_type
  root_volume_size      = var.mongo_root_volume_size
  data_volume_size      = var.mongo_data_volume_size
  private_subnet_id     = module.network.private_subnet_id
  security_group_id     = module.security.security_group_ids.mongo
  instance_profile_name = module.security.instance_profile_names.mongo
  parameter_path        = module.secrets.parameter_path
  backups_bucket_name   = module.storage.backups_bucket_name
  storage_kms_key_arn   = module.storage.kms_key_arn
  user_data_template    = "${path.root}/../../userdata/mongo.yaml.tftpl"
  depends_on            = [module.network, module.security, module.secrets, module.storage]
}

module "compute_app" {
  source                = "../../modules/compute_app"
  ami_id                = data.aws_ami.ubuntu_2404_arm64.id
  project_name          = var.project_name
  environment           = var.environment
  region                = var.aws_region
  instance_type         = var.app_instance_type
  root_volume_size      = var.app_root_volume_size
  public_subnet_id      = module.network.public_subnet_id
  security_group_id     = module.security.security_group_ids.app
  instance_profile_name = module.security.instance_profile_names.app
  parameter_path        = module.secrets.parameter_path
  mongo_private_ip      = module.compute_mongo.private_ip
  storage_kms_key_arn   = module.storage.kms_key_arn
  user_data_template    = "${path.root}/../../userdata/app.yaml.tftpl"
  depends_on            = [module.network, module.security, module.secrets, module.storage]
}

module "compute_agents" {
  source                       = "../../modules/compute_agents"
  ami_id                       = data.aws_ami.ubuntu_2404_arm64.id
  project_name                 = var.project_name
  environment                  = var.environment
  region                       = var.aws_region
  instance_type                = var.agent_instance_type
  root_volume_size             = var.agent_root_volume_size
  private_subnet_id            = module.network.private_subnet_id
  agents_security_group_id     = module.security.security_group_ids.agents
  sim_security_group_id        = module.security.security_group_ids.sim
  instance_profile_names       = module.security.instance_profile_names
  parameter_path               = module.secrets.parameter_path
  user_data_template           = "${path.root}/../../userdata/agent.yaml.tftpl"
  simulator_user_data_template = "${path.root}/../../userdata/simulator.yaml.tftpl"
  storage_kms_key_arn          = module.storage.kms_key_arn
  depends_on                   = [module.network, module.security, module.secrets, module.storage]
}

module "dns_tls" {
  source          = "../../modules/dns_tls"
  domain_name     = var.domain_name
  route53_zone_id = var.route53_zone_id
  app_public_ip   = module.compute_app.public_ip
}
