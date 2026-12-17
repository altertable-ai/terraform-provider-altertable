data "altertable_user" "admins" {
  for_each = toset(["dana@example.com", "eli@example.com"])
  email    = each.value
}

# Applies to everyone but the admins, the loader and Cousteau.
resource "altertable_access_policy_binding" "pii_masking" {
  environment_id      = altertable_environment.example.id
  access_policy_id    = altertable_access_policy.pii_masking.id
  applies_to_everyone = true

  except = concat(
    [for user in data.altertable_user.admins : { user_id = user.id }],
    [
      { service_account_id = altertable_service_account.loader.id },
      { bot_slug = "cousteau" },
    ],
  )
}

# Applies only to the users of each site.
locals {
  site_users = {
    "12" = ["alice@example.com", "bob@example.com"]
    "31" = ["carol@example.com"]
  }
}

data "altertable_user" "site_users" {
  for_each = toset(flatten(values(local.site_users)))
  email    = each.value
}

resource "altertable_access_policy_binding" "site" {
  for_each = local.site_users

  environment_id      = altertable_environment.example.id
  access_policy_id    = altertable_access_policy.site[each.key].id
  applies_to_everyone = false

  subjects = [for email in each.value : { user_id = data.altertable_user.site_users[email].id }]
}
