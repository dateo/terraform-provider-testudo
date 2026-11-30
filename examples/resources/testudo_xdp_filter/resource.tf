# Early drop on the uplink, before the packet filter: SYN rate limit and
# the ports that may come in at all.
resource "testudo_xdp_filter" "uplink" {
  name       = "uplink"
  interfaces = [testudo_interface.uplink_a.id]
  mode       = "native"
  syn_rate   = 10000
  tcp_ports  = ["22", "443"]
  enabled    = true
}
