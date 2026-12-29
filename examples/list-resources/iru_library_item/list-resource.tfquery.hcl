# Every library item that iru_library_item can manage.
list "iru_library_item" "all" {
  provider         = iru
  include_resource = true
  limit            = 1000 # the default is 100
}

# Only the Auto Apps.
list "iru_library_item" "auto_apps" {
  provider = iru
  config {
    type = "auto_app"
  }
}
