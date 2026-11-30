# DHCP for the LAN: a pool, the router and DNS server handed out, and fixed
# addresses. A reservation for a host takes the host's hardware address and
# its address in the subnet, and follows the host when it changes.
resource "testudo_dhcp_scope" "lan" {
  name          = "lan"
  scope         = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  interface     = testudo_interface.lan.id
  subnet        = "10.20.0.0/16"
  pools         = ["10.20.100.1-10.20.199.254"]
  router        = "10.20.0.1"
  dns_servers   = ["10.20.0.1"]
  domain        = "lan.example.org"
  lease_seconds = 3600
  register_dns  = true
  enabled       = true
  reservations = [
    { host = testudo_host.web1.id },
    { address = "10.20.0.60", mac = "02:00:5e:10:00:60", hostname = "scanner" },
  ]
}
