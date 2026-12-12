# A radio is one Wi-Fi card of a node: its band, channel and country.
resource "testudo_wifi_radio" "office_5g" {
  name     = "office-5g"
  scope    = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  device   = "wlan0"
  band     = "5ghz"
  channel  = 36
  width    = 80
  standard = "ax"
  country  = "DE"
  enabled  = true
}
