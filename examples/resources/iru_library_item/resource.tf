# An Auto App. The catalog sets its name, so the label tells it apart.
resource "iru_library_item" "editor" {
  type             = "auto_app"
  catalog_entry_id = "00000000-0000-0000-0000-000000000000"
  label            = "Engineering"

  configuration = jsonencode({
    installation = {
      mode        = "continuously_enforce"
      add_to_dock = true
    }
    version_enforcement = {
      mode             = "newest"
      delay_days       = 7
      enforcement_time = "12:00"
    }
  })
}

resource "iru_library_item" "filevault" {
  type = "filevault"
  name = "FileVault"

  configuration = jsonencode({
    enforcement = {
      mode                = "deferred"
      max_bypass_attempts = 3
    }
    recovery_key = {
      show_to_user = false
      escrow = {
        auto_rotate_after_days = 90
      }
    }
  })

  # Recommended for imported items: destroying the resource deletes the item.
  lifecycle {
    prevent_destroy = true
  }
}

# The secret is ephemeral, so it is in neither the plan nor the state. It can also
# come from an ephemeral resource of another provider.
variable "passport_client_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "iru_library_item" "passport" {
  type = "passport"
  name = "Passport"

  configuration = jsonencode({
    authentication = {
      provider                 = "okta"
      openid_configuration_url = "https://login.example.com/.well-known/openid-configuration"
      password_sync_client_id  = "example-client-id"
    }
    provisioning = {
      user_permissions = { mode = "standard" }
      linking          = { mode = "prompt_when_match" }
    }
    access = {
      idp_user_access   = { mode = "allow_all" }
      local_user_access = { mode = "admins_only" }
    }
    login_window = {
      lock_message  = { mode = "none" }
      policy_banner = { mode = "none" }
    }
    help_window = {
      support = { header = "IT Support" }
    }
  })

  configuration_wo = jsonencode({
    authentication = {
      client_secret = var.passport_client_secret
    }
  })
  configuration_wo_version = 1 # change it whenever the secret changes
}
