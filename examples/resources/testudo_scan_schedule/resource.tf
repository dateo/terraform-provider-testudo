# Scan a network for its services every night. A schedule runs on one
# node: its id.
variable "scanner_node_id" {
  type = string
}

resource "testudo_scan_schedule" "lan" {
  name    = "lan-services"
  scope   = var.scanner_node_id
  target  = "zone:lan"
  profile = "services"
  every   = "24h"
  enabled = true
}
