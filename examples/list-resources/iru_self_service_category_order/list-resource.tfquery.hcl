# The one order of the categories of the tenant, with config for import.
list "iru_self_service_category_order" "this" {
  provider         = iru
  include_resource = true
}
