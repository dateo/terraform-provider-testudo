# Answer SNMP on the LAN interface (testudo_interface.lan from its example)
# for the monitoring user (testudo_snmp_user example).
resource "testudo_snmp_agent" "lan" {
  name       = "lan"
  interfaces = [testudo_interface.lan.id]
  allow_from = ["10.20.0.0/24"]
  users      = [testudo_snmp_user.monitoring.id]
  location   = "Server room, rack 4"
  contact    = "netops@example.org"
  enabled    = true
}
