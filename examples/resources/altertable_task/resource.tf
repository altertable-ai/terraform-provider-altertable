# An agent run every morning, with read access to the environment only.
resource "altertable_task" "revenue_check" {
  environment_id = altertable_environment.production.id
  title          = "Daily revenue check"
  schedules      = ["0 6 * * *"]

  run_as = {
    mode = "specific_permissions"
    roles = [
      { role = "organization:member", resource_id = var.organization_id },
      { role = "environment:reader", resource_id = altertable_environment.production.id },
    ]
  }

  ask_ai = {
    instructions = "Compare yesterday's revenue with the same day last week and flag any drop above 10%."
  }
}

# A script from a repository, run as an existing service account.
# Credentials go in the write-only secrets_wo: their values never reach the state.
resource "altertable_task" "stripe_sync" {
  environment_id = altertable_environment.production.id
  title          = "Stripe sync"
  schedules      = ["*/30 * * * *"]

  run_as = {
    mode               = "service_account"
    service_account_id = altertable_service_account.etl.id
  }

  sandboxed_script = {
    repository        = { provider = "github", repo_full_name = "acme/data-pipelines", git_ref = "main" }
    working_directory = "stripe"
    script_runtime    = "bash"
    script            = "./sync.sh" # entry point inside the checkout
  }

  secrets_wo         = { SECRET_STRIPE_API_KEY = var.stripe_api_key }
  secrets_wo_version = 1 # bump to send rotated values
}

# A dbt project built every night, as the same service account.
resource "altertable_task" "nightly_dbt" {
  environment_id = altertable_environment.production.id
  schedules      = ["0 2 * * *"]

  run_as = {
    mode               = "service_account"
    service_account_id = altertable_service_account.etl.id
  }

  dbt_run = {
    repository         = { provider = "github", repo_full_name = "acme/analytics" }
    target_database_id = altertable_catalog.warehouse.id
    target_schema      = "analytics"
    dbt_select         = "tag:nightly"
    dbt_vars           = jsonencode({ start_date = "2024-01-01" })
  }
}

# A dlt pipeline loading into a lakehouse schema every hour.
# dlt_run tasks are created paused unless active is set.
resource "altertable_task" "crm_load" {
  environment_id = altertable_environment.production.id
  title          = "CRM load"
  schedules      = ["0 * * * *"]
  active         = true

  run_as = {
    mode               = "service_account"
    service_account_id = altertable_service_account.etl.id
  }

  dlt_run = {
    script             = file("${path.module}/crm_pipeline.py")
    target_database_id = altertable_catalog.warehouse.id
    target_schema      = "crm"
  }

  secrets_wo         = { SECRET_CRM_API_KEY = var.crm_api_key }
  secrets_wo_version = 1
}
