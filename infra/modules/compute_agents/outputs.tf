output "instance_ids" {
  value = merge(
    { for id, instance in aws_instance.agents : id => instance.id },
    { "sim-01" = aws_instance.simulator.id }
  )
}
output "private_ips" {
  value = merge(
    { for id, instance in aws_instance.agents : id => instance.private_ip },
    { "sim-01" = aws_instance.simulator.private_ip }
  )
}
output "ami_id" { value = var.ami_id }
