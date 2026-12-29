# The token is ephemeral, so it is in neither the plan nor the state. It can also come
# from an ephemeral resource of another provider. Set it from the .p7m file, for example:
# export TF_VAR_ade_server_token="$(base64 < server_token.p7m | tr -d '\n')"
variable "ade_server_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "iru_ade_integration" "business_manager" {
  device_assignment = {
    mode         = "blueprint"
    blueprint_id = "00000000-0000-0000-0000-000000000000"
  }
  support_email = "it@example.com"
  support_phone = "555-0100"

  server_token_wo         = var.ade_server_token
  server_token_wo_version = 1 # change it to renew with a new token

  # Destroying the resource disconnects Automated Device Enrollment.
  lifecycle {
    prevent_destroy = true
  }
}
