resource "testudo_bridge" "lab" {
  name    = "lab"
  device  = "br0"
  scope   = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  ports   = [testudo_interface.lan.id]
  stp     = true
  enabled = true
}
