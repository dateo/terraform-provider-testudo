# Relay DHCP from the LAN to a central server.
resource "testudo_dhcp_relay" "lan" {
  name       = "lan"
  interfaces = [testudo_interface.lan.id]
  servers    = ["10.0.0.67"]
  enabled    = true
}
