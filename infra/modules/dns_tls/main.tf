locals {
  sslip_hostname = "${replace(var.app_public_ip, ".", "-")}.sslip.io"
  hostname       = trimspace(var.domain_name) != "" ? trimspace(var.domain_name) : local.sslip_hostname
  create_record  = trimspace(var.domain_name) != "" && trimspace(var.route53_zone_id) != ""
  mode           = trimspace(var.domain_name) == "" ? "sslip.io" : (local.create_record ? "route53" : "external-domain-manual-record")
}

resource "aws_route53_record" "app" {
  count   = local.create_record ? 1 : 0
  zone_id = var.route53_zone_id
  name    = local.hostname
  type    = "A"
  ttl     = 300
  records = [var.app_public_ip]
}
