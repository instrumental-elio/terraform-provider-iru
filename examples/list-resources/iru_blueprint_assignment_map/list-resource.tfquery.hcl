# The assignment map of every blueprint that has one.
list "iru_blueprint_assignment_map" "all" {
  provider         = iru
  include_resource = true
}

# Only the map of the blueprint named "Core".
list "iru_blueprint_assignment_map" "core" {
  provider = iru
  config {
    name = "Core"
  }
}
