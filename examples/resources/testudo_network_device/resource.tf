# A core switch polled with the SNMPv3 profile.
resource "testudo_network_device" "core1" {
  name    = "core1"
  address = "10.20.0.2"
  match   = "10.20.0.2"
  profile = testudo_snmp_profile.v3.id
  adapter = "cisco"
  role    = "core"
}
