# A switch that asks Testudo's RADIUS server for network access decisions.
# Its shared secret is a credential (testudo_credential.radius from the
# RADIUS server example).
resource "testudo_radius_client" "core_switch" {
  name      = "core-switch"
  addresses = ["10.0.10.2"]
  secret    = testudo_credential.radius.id
  vendor    = "aruba-cx"
  coa       = true
}
