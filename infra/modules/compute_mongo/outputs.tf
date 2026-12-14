output "instance_id" { value = aws_instance.mongo.id }
output "private_ip" { value = aws_instance.mongo.private_ip }
output "ami_id" { value = var.ami_id }
