# A gateway is a next hop on an interface. Gateways of one group and the
# same priority share the traffic; a higher priority is a backup tier.
resource "testudo_gateway" "isp_a" {
  name      = "isp-a"
  scope     = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  address   = "198.51.100.1"
  interface = testudo_interface.uplink_a.id
  group     = "internet"
  priority  = 10
  monitor   = "198.51.100.1"
  enabled   = true
}
