# The branding always exists: import it (see Import below), then manage it here.
resource "iru_self_service_branding" "this" {
  text         = "Example Corp"
  subtext      = "Apps and tools for work"
  logo_id      = iru_upload.logo.id
  dark_logo_id = iru_upload.dark_logo.id
}

# Each logo has a file type of its own.
resource "iru_upload" "logo" {
  file_type = "self_service_branding_logo"
  source    = "${path.module}/logo.png"
}

resource "iru_upload" "dark_logo" {
  file_type = "self_service_branding_dark_logo"
  source    = "${path.module}/logo-dark.png"
}
