# iru_upload sends the installer to Iru. A changed file is uploaded again, and the app is
# updated in place with the new file.
resource "iru_upload" "swift_dialog" {
  file_type = "custom_app_installer"
  source    = "${path.module}/dialog-2.5.6.pkg"
}

resource "iru_custom_app" "swift_dialog" {
  name = "swiftDialog"

  installer = {
    mode    = "package"
    file_id = iru_upload.swift_dialog.id
  }

  install_enforcement = {
    mode = "install_once"
  }
}

# An archive that is expanded to a folder, and installed again when the audit fails.
resource "iru_upload" "tool" {
  file_type = "custom_app_installer"
  source    = "${path.module}/example-tool.zip"
}

resource "iru_custom_app" "tool" {
  name               = "Example Tool"
  postinstall_script = file("${path.module}/postinstall.sh")

  installer = {
    mode           = "zip"
    file_id        = iru_upload.tool.id
    unzip_location = "/usr/local/example-tool"
  }

  install_enforcement = {
    mode         = "audit_and_enforce"
    audit_script = file("${path.module}/audit.sh")
  }
}

# An app that users install from Self Service.
data "iru_self_service_categories" "utilities" {
  name = "Utilities"
}

resource "iru_upload" "editor" {
  file_type = "custom_app_installer"
  source    = "${path.module}/example-editor.dmg"
}

resource "iru_upload" "editor_icon" {
  file_type = "self_service_icon"
  source    = "${path.module}/example-editor.png"
}

resource "iru_custom_app" "editor" {
  name = "Example Editor"

  installer = {
    mode    = "disk_image"
    file_id = iru_upload.editor.id
  }

  install_enforcement = {
    mode = "self_service_only"
  }

  self_service = {
    category_id       = one(data.iru_self_service_categories.utilities.results).id
    short_description = "Edits text files."
    icon_id           = iru_upload.editor_icon.id
  }
}
