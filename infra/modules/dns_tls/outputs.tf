output "hostname" { value = local.hostname }
output "dashboard_url" { value = "${var.app_url_scheme}://${local.hostname}" }
output "dns_mode" { value = local.mode }
output "route53_record_created" { value = local.create_record }
