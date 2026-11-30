# Let the admins in the LAN open TCP connections into the DMZ, and log
# them. References point at other objects by id, so Terraform creates the
# zones and the alias first and deletes the rule before them.
resource "testudo_filter_rule" "admins_to_dmz" {
  name           = "admins-to-dmz"
  action         = "accept"
  protocol       = "tcp"
  from_zones     = [testudo_zone.lan.id]
  from_addresses = [testudo_alias.admins.id]
  to_zones       = [testudo_zone.dmz.id]
  states         = ["new"]
  log            = true
  sequence       = 100
  ticket         = "CHG-1234"
}

# Traffic to the firewall itself: the zone this-firewall.
resource "testudo_filter_rule" "lan_dns" {
  name       = "lan-dns-to-firewall"
  action     = "accept"
  protocol   = "udp"
  from_zones = [testudo_zone.lan.id]
  to_zones   = ["this-firewall"]
  sequence   = 110
}

# Drop what comes from the blocked countries, before everything else.
resource "testudo_filter_rule" "block_countries" {
  name           = "block-countries"
  action         = "drop"
  protocol       = "any"
  from_addresses = [testudo_alias.blocked_countries.id]
  sequence       = 10

  timeouts = {
    create = "20m"
  }
}
