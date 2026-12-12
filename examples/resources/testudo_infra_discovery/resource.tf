# Finds the switches and routers of the management network every 15
# minutes, starting at the core switch and following LLDP and CDP.
resource "testudo_infra_discovery" "mgmt" {
  name             = "mgmt"
  seeds            = ["10.20.0.2"]
  networks         = ["10.20.0.0/22"]
  profiles         = [testudo_snmp_profile.v3.id]
  every            = "15m"
  follow_neighbors = true
  enabled          = true
}
