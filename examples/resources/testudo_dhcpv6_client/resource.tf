# Ask the upstream for an IPv6 prefix on the uplink.
resource "testudo_dhcpv6_client" "uplink" {
  name          = "uplink"
  scope         = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  interface     = testudo_interface.uplink_a.id
  prefix_length = 56
  enabled       = true
}
