# Router advertisements for the LAN's IPv6 network: clients configure their
# own addresses (SLAAC) and learn the DNS server and search domain.
resource "testudo_router_advert" "lan" {
  name      = "lan"
  scope     = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  interface = testudo_interface.lan.id
  mode      = "slaac"
  prefixes  = ["2001:db8:20::/64"]
  dns       = ["2001:db8:20::1"]
  domains   = ["lan.example.org"]
  enabled   = true
}
