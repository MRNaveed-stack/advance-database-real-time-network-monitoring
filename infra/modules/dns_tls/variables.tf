variable "domain_name" {
  type    = string
  default = ""
}
variable "route53_zone_id" {
  type    = string
  default = ""
}
variable "app_public_ip" { type = string }
variable "app_url_scheme" {
  type    = string
  default = "https"
}
