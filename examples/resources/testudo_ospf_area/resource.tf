resource "testudo_ospf_area" "backbone" {
  name       = "backbone"
  scope      = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  area       = "0.0.0.0"
  interfaces = [testudo_interface.lan.id]
  enabled    = true
}
