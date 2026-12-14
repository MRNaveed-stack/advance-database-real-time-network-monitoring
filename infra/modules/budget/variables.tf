variable "project_name" {
  type = string
}
variable "environment" {
  type = string
}
variable "admin_email" {
  type    = string
  default = ""
}
variable "budget_limit_usd" {
  type    = number
  default = 80
}
