variable "aws_region" {
  description = "AWS region for all resources."
  type        = string
  default     = "ap-south-1"
}

variable "project_name" {
  description = "Short project name used in resource names."
  type        = string
  default     = "rms"
  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,10}$", var.project_name))
    error_message = "project_name must be 2-11 lowercase letters, digits, or hyphens and begin with a letter."
  }
}

variable "environment" {
  description = "Deployment environment name."
  type        = string
  default     = "prod"
  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,10}$", var.environment))
    error_message = "environment must be 2-11 lowercase letters, digits, or hyphens and begin with a letter."
  }
}

variable "admin_email" {
  description = "Email destination for AWS Budget alerts."
  type        = string
  default     = ""
  validation {
    condition     = var.admin_email == "" || can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.admin_email))
    error_message = "admin_email must be a valid email address when set."
  }
}

variable "domain_name" {
  description = "Optional custom DNS name. Empty selects sslip.io after the Elastic IP is created."
  type        = string
  default     = ""
}

variable "route53_zone_id" {
  description = "Optional Route53 hosted zone ID for domain_name."
  type        = string
  default     = ""
}

variable "allowed_admin_cidr" {
  description = "Optional single IPv4 CIDR for future demonstration access; no SSH rule is created in Phase 1."
  type        = string
  default     = ""
  validation {
    condition     = var.allowed_admin_cidr == "" || can(cidrhost(var.allowed_admin_cidr, 0))
    error_message = "allowed_admin_cidr must be a valid IPv4 CIDR or empty."
  }
}

variable "budget_limit_usd" {
  description = "Monthly AWS cost budget in USD."
  type        = number
  default     = 80
  validation {
    condition     = var.budget_limit_usd > 0
    error_message = "budget_limit_usd must be greater than zero."
  }
}

variable "vpc_cidr" {
  description = "CIDR range for the project VPC."
  type        = string
  default     = "10.20.0.0/16"
}

variable "nat_instance_type" {
  description = "ARM burstable NAT instance type."
  type        = string
  default     = "t4g.nano"
}

variable "mongo_instance_type" {
  description = "ARM instance size for the MongoDB replica-set host."
  type        = string
  default     = "t4g.medium"
}

variable "app_instance_type" {
  description = "ARM instance size for Caddy, Go API, and the React frontend."
  type        = string
  default     = "t4g.small"
}

variable "agent_instance_type" {
  description = "ARM instance size for Kali fallback, Linux agents, and simulator."
  type        = string
  default     = "t4g.micro"
}

variable "mongo_root_volume_size" {
  description = "Encrypted gp3 root disk for mongo-01 in GiB."
  type        = number
  default     = 8
}

variable "mongo_data_volume_size" {
  description = "Encrypted gp3 MongoDB data disk mounted at /var/lib/mongodb in GiB."
  type        = number
  default     = 20
}

variable "app_root_volume_size" {
  description = "Encrypted gp3 root disk for app-01 in GiB."
  type        = number
  default     = 8
}

variable "agent_root_volume_size" {
  description = "Encrypted gp3 root disk for each monitoring VM in GiB."
  type        = number
  default     = 8
}

variable "mongo_port" {
  description = "MongoDB listener port."
  type        = number
  default     = 27017
}

variable "availability_zone" {
  description = "Availability zone for the single-AZ Phase 1 network."
  type        = string
  default     = "ap-south-1a"
}
