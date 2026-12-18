# Masks every column tagged pii, in every catalog of the environment.
resource "altertable_access_policy" "pii_masking" {
  environment_id = altertable_environment.example.id
  name           = "PII masking"
  description    = "Masks every column tagged pii"

  mask {
    target = { tags = ["pii"] }

    replacement = {
      by_type = {
        VARCHAR = { sql = "'***'" }
        JSON    = { sql = "'\"***\"'" }
        DECIMAL = { sql = "round(val, -3)" }
        DATE    = { sql = "date_trunc('year', val)" }
      }
      default = { sql = "NULL" }
    }
  }
}

# One policy per site: each keeps the rows of its site only, in two catalogs.
locals {
  sites = toset(["12", "31"])
}

resource "altertable_access_policy" "site" {
  for_each = local.sites

  environment_id = altertable_environment.example.id
  name           = "Site ${each.key}"
  description    = "Rows of site ${each.key} only, in shipments and dbt"

  row_filter {
    target = { table_patterns = ["shipments.*", "dbt.*"] }
    filter = { sql = "site_id = ${each.key}" }
  }
}

# Scoped to one catalog: table patterns are relative to it.
resource "altertable_access_policy" "salary_band" {
  environment_id = altertable_environment.example.id
  catalog_id     = altertable_catalog.hr.id
  name           = "Salary band"

  mask {
    target = { columns = ["salary"], table_patterns = ["hr.employees"] }

    replacement = {
      by_type = {
        DECIMAL = { sql = "round(val, -4)" }
      }
    }
  }
}

# Analysts see the marts and reporting schemas only; the reporting views read
# the tables behind them on their behalf.
resource "altertable_access_policy" "analysts" {
  environment_id = altertable_environment.example.id
  name           = "Analysts"

  visibility_allowlist {
    target = { table_patterns = ["dbt.marts.*"] }
  }

  visibility_allowlist {
    target          = { table_patterns = ["dbt.reporting.*"] }
    authorize_views = true
  }
}
