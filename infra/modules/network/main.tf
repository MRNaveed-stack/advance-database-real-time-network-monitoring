data "aws_region" "current" {}
locals {
  name = "${var.project_name}-${var.environment}"
  az   = var.availability_zone
}
resource "aws_vpc" "main" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags                 = { Name = "${local.name}-vpc", Module = "network" }
}
resource "aws_internet_gateway" "main" {
  vpc_id = aws_vpc.main.id
  tags   = { Name = "${local.name}-igw", Module = "network" }
}
resource "aws_subnet" "public" {
  vpc_id                  = aws_vpc.main.id
  cidr_block              = cidrsubnet(var.vpc_cidr, 8, 1)
  availability_zone       = local.az
  map_public_ip_on_launch = true
  tags                    = { Name = "${local.name}-public-a", Module = "network", Tier = "public" }
}
resource "aws_subnet" "private" {
  vpc_id            = aws_vpc.main.id
  cidr_block        = cidrsubnet(var.vpc_cidr, 8, 2)
  availability_zone = local.az
  tags              = { Name = "${local.name}-private-a", Module = "network", Tier = "private" }
}
resource "aws_route_table" "public" {
  vpc_id = aws_vpc.main.id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.main.id
  }
  tags = { Name = "${local.name}-public", Module = "network" }
}
resource "aws_route_table_association" "public" {
  subnet_id      = aws_subnet.public.id
  route_table_id = aws_route_table.public.id
}
resource "aws_route_table" "private" {
  vpc_id = aws_vpc.main.id
  tags   = { Name = "${local.name}-private", Module = "network" }
}
resource "aws_route_table_association" "private" {
  subnet_id      = aws_subnet.private.id
  route_table_id = aws_route_table.private.id
}
resource "aws_security_group" "nat" {
  name        = "${local.name}-nat"
  description = "NAT instance forwarding from the private subnet."
  vpc_id      = aws_vpc.main.id
  ingress {
    description = "Forward private subnet egress through NAT."
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = [aws_subnet.private.cidr_block]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${local.name}-nat", Module = "network" }
}
data "aws_iam_policy_document" "nat_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}
resource "aws_iam_role" "nat" {
  name               = "${local.name}-nat"
  assume_role_policy = data.aws_iam_policy_document.nat_assume.json
  tags               = { Name = "${local.name}-nat", Module = "network", Role = "nat" }
}
resource "aws_iam_role_policy_attachment" "nat_ssm" {
  role       = aws_iam_role.nat.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}
resource "aws_iam_instance_profile" "nat" {
  name = "${local.name}-nat"
  role = aws_iam_role.nat.name
  tags = { Name = "${local.name}-nat", Module = "network" }
}
resource "aws_instance" "nat" {
  ami                         = var.nat_ami_id
  instance_type               = var.nat_instance_type
  subnet_id                   = aws_subnet.public.id
  vpc_security_group_ids      = [aws_security_group.nat.id]
  iam_instance_profile        = aws_iam_instance_profile.nat.name
  associate_public_ip_address = true
  source_dest_check           = false
  user_data_replace_on_change = true
  user_data                   = <<-USERDATA
    #!/bin/bash
    set -euo pipefail
    private_cidr='${aws_subnet.private.cidr_block}'
    for attempt in $(seq 1 8); do
      if dnf -y --setopt=retries=5 install iptables-services; then break; fi
      [ "$attempt" -lt 8 ] || { logger -t rms-nat 'Could not install iptables-services after retries.'; exit 1; }
      sleep 15
    done
    egress_iface=$(ip -o route get 1.1.1.1 | awk '{ for (i = 1; i <= NF; i++) if ($i == "dev") { print $(i + 1); exit } }')
    [ -n "$egress_iface" ] || { logger -t rms-nat 'No public egress interface was found.'; exit 1; }
    sysctl -w net.ipv4.ip_forward=1
    echo 'net.ipv4.ip_forward = 1' > /etc/sysctl.d/99-rms-nat.conf
    iptables -t nat -C POSTROUTING -s "$private_cidr" -o "$egress_iface" -j MASQUERADE 2>/dev/null || iptables -t nat -A POSTROUTING -s "$private_cidr" -o "$egress_iface" -j MASQUERADE
    iptables -C FORWARD -s "$private_cidr" -o "$egress_iface" -j ACCEPT 2>/dev/null || iptables -I FORWARD 1 -s "$private_cidr" -o "$egress_iface" -j ACCEPT
    iptables -C FORWARD -d "$private_cidr" -i "$egress_iface" -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT 2>/dev/null || iptables -I FORWARD 1 -d "$private_cidr" -i "$egress_iface" -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
    iptables-save > /etc/sysconfig/iptables
    systemctl enable --now iptables
  USERDATA
  root_block_device {
    volume_type           = "gp3"
    volume_size           = 8
    encrypted             = true
    delete_on_termination = true
  }
  metadata_options {
    http_tokens = "required"
  }
  tags       = { Name = "${local.name}-nat-01", Module = "network", Role = "nat" }
  depends_on = [aws_route_table_association.public]
}
resource "aws_route" "private_nat" {
  route_table_id         = aws_route_table.private.id
  destination_cidr_block = "0.0.0.0/0"
  network_interface_id   = aws_instance.nat.primary_network_interface_id
}
resource "aws_vpc_endpoint" "s3" {
  vpc_id            = aws_vpc.main.id
  service_name      = "com.amazonaws.${data.aws_region.current.name}.s3"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.public.id, aws_route_table.private.id]
  tags              = { Name = "${local.name}-s3", Module = "network" }
}
