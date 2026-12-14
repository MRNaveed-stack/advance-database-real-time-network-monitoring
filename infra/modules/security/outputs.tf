output "security_group_ids" {
  value = {
    app    = aws_security_group.app.id
    mongo  = aws_security_group.mongo.id
    agents = aws_security_group.agents.id
    sim    = aws_security_group.sim.id
  }
}
output "instance_profile_names" { value = { for key, profile in aws_iam_instance_profile.instance : key => profile.name } }
