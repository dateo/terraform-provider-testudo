# A gateway is a next hop on an interface. Gateways of one group share the
# traffic by weight, and the one with the lowest priority is used first.
resource "testudo_gateway" "isp_a" {
  name      = "isp-a"
  scope     = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  address   = "198.51.100.1"
  interface = testudo_interface.uplink_a.id
  group     = "internet"
  priority  = 10
  weight    = 1
  monitor   = "198.51.100.1"
  enabled   = true
}
