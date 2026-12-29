# Devices can't be created: import one that has not enrolled (see Import below), then
# manage these settings. A setting that is left out is cleared in Iru.
resource "iru_ade_device" "loaner" {
  device_assignment = {
    mode         = "blueprint"
    blueprint_id = "00000000-0000-0000-0000-000000000000"
  }
  user_id   = "00000000-0000-0000-0000-000000000000"
  asset_tag = "IT-0042"
  tag_ids   = ["00000000-0000-0000-0000-000000000000"]
}
