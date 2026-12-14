output "vpc_id" { value = aws_vpc.main.id }
output "public_subnet_id" { value = aws_subnet.public.id }
output "private_subnet_id" { value = aws_subnet.private.id }
output "public_subnet_cidr" { value = aws_subnet.public.cidr_block }
output "private_subnet_cidr" { value = aws_subnet.private.cidr_block }
output "nat_instance_id" { value = aws_instance.nat.id }
