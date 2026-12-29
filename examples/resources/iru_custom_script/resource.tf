resource "iru_custom_script" "hello" {
  name                = "Hello World"
  execution_frequency = "once"
  audit_script        = file("${path.module}/hello.sh")
}

# A script that users run from Self Service.
data "iru_self_service_categories" "utilities" {
  name = "Utilities"
}

resource "iru_upload" "reset_icon" {
  file_type = "self_service_icon"
  source    = "${path.module}/reset-icon.png"
}

resource "iru_custom_script" "reset_printing" {
  name                = "Reset printing"
  execution_frequency = "self_service_only"
  audit_script        = file("${path.module}/reset-printing.sh")

  self_service = {
    category_id         = one(data.iru_self_service_categories.utilities.results).id
    display_name        = "Reset printing"
    short_description   = "Removes every printer and starts over."
    icon_id             = iru_upload.reset_icon.id
    action_button_label = "Reset"

    long_description = {
      text         = "Your printers are removed. Add them again afterwards."
      require_read = true
    }

    information_link = {
      label = "Printing help"
      url   = "https://help.example.com/printing"
    }
  }

  liftoff = {
    mode = "after_liftoff"
  }
}
