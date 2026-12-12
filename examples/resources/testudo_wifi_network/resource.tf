# A WPA2/WPA3 network on the radio, joined to the LAN bridge. The
# passphrase is a credential of type psk; it never reaches Terraform's state.
variable "office_wifi_passphrase" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "office_wifi" {
  name             = "office-wifi"
  type             = "psk"
  value_wo         = var.office_wifi_passphrase
  value_wo_version = 1
}

resource "testudo_wifi_network" "office" {
  name       = "office"
  scope      = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  radio      = testudo_wifi_radio.office_5g.id
  ssid       = "Example Office"
  security   = "wpa2-wpa3"
  credential = testudo_credential.office_wifi.id
  bridge     = testudo_bridge.lab.id
  isolate    = true
  enabled    = true
}
