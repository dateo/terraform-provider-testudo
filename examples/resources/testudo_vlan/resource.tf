# VLANs, bonds and bridges are links of one node.
resource "testudo_vlan" "guests" {
  name     = "guests"
  device   = "eth1.30"
  scope    = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  parent   = testudo_interface.lan.id
  vid      = 30
  protocol = "802.1q"
  enabled  = true
}
