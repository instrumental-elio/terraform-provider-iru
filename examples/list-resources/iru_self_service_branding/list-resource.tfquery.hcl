# The one Self Service branding of the tenant, with config for import.
list "iru_self_service_branding" "this" {
  provider         = iru
  include_resource = true
}
