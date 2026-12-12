# Networks of one site with the same SSID on several nodes: clients roam
# between them with fast roaming (802.11r) and neighbour reports. The
# networks (2 to 8) share their SSID, security and passphrase credential.
resource "testudo_wifi_roaming_group" "office" {
  name     = "office"
  scope    = "site:8b1d6a3e-2f4c-4d7a-9e21-5c0f3b7a9d14"
  networks = [testudo_wifi_network.office.id, testudo_wifi_network.office_upstairs.id]
  enabled  = true
}
