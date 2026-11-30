# The firewall's base policy. There is one per scope; this one covers the
# global scope (the default).
resource "testudo_firewall_policy" "global" {
  name                    = "default"
  default_deny            = true
  allow_established       = true
  allow_loopback          = true
  allow_icmp              = true
  drop_invalid            = true
  management_zones        = [testudo_zone.lan.id]
  allow_tcp_ports         = ["22"]
  tcp_established_timeout = "2h"
  log_drops               = true
  log_prefix              = "testudo"
}
