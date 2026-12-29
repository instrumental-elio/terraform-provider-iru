# Every device gets the Wi-Fi profile. Supervised devices also get an app, and all
# others get a script.
resource "iru_blueprint_assignment_map" "core" {
  blueprint_id                 = iru_blueprint.core.id
  all_devices_library_item_ids = [iru_custom_profile.wifi.id]

  conditional_blocks = jsonencode([
    {
      conditional_nodes = [
        {
          conditions = {
            type = "all_of"
            nodes = [
              {
                type         = "condition"
                attribute_id = "device.is_supervised"
                operator     = "equals"
                value        = true
              },
            ]
          }
          library_item_ids = [iru_custom_app.tool.id]
        },
      ]
      else_node = {
        library_item_ids = [iru_custom_script.hello.id]
      }
    },
  ])
}
