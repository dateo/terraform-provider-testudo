# Find the network's devices from the core switch, following LLDP
# neighbours within the management network.
resource "testudo_infra_discovery" "mgmt" {
  name             = "mgmt"
  seeds            = ["10.20.0.2"]
  networks         = ["10.20.0.0/24"]
  profiles         = [testudo_snmp_profile.v3.id]
  every            = "6h"
  follow_neighbors = true
  enabled          = true
}
