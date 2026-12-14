output "enabled" { value = var.admin_email != "" }
output "budget_name" { value = var.admin_email == "" ? null : aws_budgets_budget.monthly[0].name }
