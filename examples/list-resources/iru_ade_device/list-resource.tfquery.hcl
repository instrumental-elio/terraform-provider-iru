# Every device that has not enrolled, with config for import.
list "iru_ade_device" "all" {
  provider         = iru
  include_resource = true
  limit            = 1000
}
