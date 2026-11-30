# The LAN's resolver: forwards to upstream servers, one domain to the
# corporate DNS, and answers for the local domain.
resource "testudo_dns_resolver" "lan" {
  name         = "lan"
  scope        = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  mode         = "forward"
  upstreams    = ["9.9.9.9", "149.112.112.112"]
  interfaces   = [testudo_interface.lan.id]
  allow_from   = ["10.20.0.0/16"]
  local_domain = "lan.example.org"
  dnssec       = true
  enabled      = true
  domain_forwards = [
    { domain = "corp.example.org", servers = ["10.0.0.53"] },
  ]
}
