# Look up by slug…
data "altertable_task" "revenue_check" {
  environment_id = altertable_environment.production.id
  slug           = "TSK-12"
}

# …or by ID
data "altertable_task" "stripe_sync" {
  environment_id = altertable_environment.production.id
  id             = "3b9f2e1d-8c7a-4f5b-a6d3-1e0c9b8a7f6e"
}
