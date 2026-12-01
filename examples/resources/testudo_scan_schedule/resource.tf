# Scan a network for its services every night. A schedule runs on one
# node.
data "testudo_cluster_node" "fw1" {
  name = "fw1"
}

resource "testudo_scan_schedule" "lan" {
  name    = "lan-services"
  scope   = "node:${data.testudo_cluster_node.fw1.id}"
  target  = "zone:lan"
  profile = "services"
  every   = "24h"
  enabled = true
}
