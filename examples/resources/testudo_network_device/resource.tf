# A switch Testudo polls with the profile from the testudo_snmp_profile
# example.
resource "testudo_network_device" "core" {
  name     = "core-sw1"
  match    = "10.20.0.2"
  address  = "10.20.0.2"
  profile  = testudo_snmp_profile.v3.id
  role     = "core"
  adapter  = "aruba-cx"
  building = "HQ"
  floor    = "1"
}
