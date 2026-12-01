# Accept RADIUS accounting from the access points' network; the shared
# secret is a credential (testudo_credential.radius from the RADIUS server
# example).
resource "testudo_radius_accounting" "aps" {
  name       = "access-points"
  clients    = ["10.0.20.0/24"]
  credential = testudo_credential.radius.id
}
