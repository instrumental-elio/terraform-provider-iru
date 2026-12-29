# One device, to import it into iru_ade_device.
data "iru_ade_devices" "loaner" {
  serial_number = "EXAMPLE001"
}

output "loaner_id" {
  value = one(data.iru_ade_devices.loaner.results[*].id)
}

# Devices that have not enrolled, and whose last enrollment profile Apple did not accept.
data "iru_ade_devices" "waiting" {
  is_enrolled = false
}

output "profile_not_assigned" {
  value = [
    for device in data.iru_ade_devices.waiting.results : device.serial_number
    if contains(["failed", "not_accessible"], coalesce(device.last_assignment_result, "none"))
  ]
}
