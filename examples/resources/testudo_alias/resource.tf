# Aliases hold content filled at run time. Fixed addresses, networks and
# ports are hosts, host groups and services in Testudo.

# The addresses the users alice and the group admins are behind right now
# (from RADIUS accounting and WireGuard peers).
resource "testudo_alias" "admins" {
  name    = "admins"
  type    = "identity"
  entries = ["alice", "group:admins"]
}

# What DNS names resolve to, followed as their answers change.
resource "testudo_alias" "update_servers" {
  name    = "update-servers"
  type    = "fqdn"
  entries = ["deb.debian.org", "security.debian.org"]
}

# Countries, by ISO code.
resource "testudo_alias" "blocked_countries" {
  name    = "blocked-countries"
  type    = "geoip"
  entries = ["KP"]
}
