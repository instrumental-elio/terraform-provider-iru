resource "iru_custom_profile" "wifi" {
  name                       = "Corp Wi-Fi"
  install_on_device_families = ["mac", "iphone", "ipad", "vision"]
  mobileconfig               = file("${path.module}/corp-wifi.mobileconfig")
}

# A signed or binary profile is not text, so it is read in base64.
resource "iru_custom_profile" "vpn" {
  name                       = "Corp VPN"
  install_on_device_families = ["mac"]
  mobileconfig_base64        = filebase64("${path.module}/corp-vpn-signed.mobileconfig")
}
