# An interface configures a device of a node: its addresses, MTU and zone.
# Testudo changes only what the interface sets, and only on the nodes its
# scope names.
resource "testudo_interface" "lan" {
  name      = "lan"
  device    = "eth1"
  scope     = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  zone      = testudo_zone.lan.id
  addresses = ["10.20.0.1/16", "2001:db8:20::1/64"]
  mtu       = 1500
  enabled   = true
}
