# An icon. The resource that shows it takes iru_upload.wiki_icon.id.
resource "iru_upload" "wiki_icon" {
  file_type = "self_service_icon"
  source    = "${path.module}/wiki-icon.png"
}

# An installer. filename sets the name the file has in Iru.
resource "iru_upload" "editor_installer" {
  file_type = "custom_app_installer"
  source    = "${path.module}/example-editor-1.4.2.pkg"
  filename  = "example-editor.pkg"
}
