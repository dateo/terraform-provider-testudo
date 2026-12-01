# A RADIUS server Testudo asks to authenticate people. The shared secret is
# a credential.
resource "testudo_credential" "radius" {
  name             = "radius-shared"
  type             = "psk"
  value_wo         = var.radius_secret
  value_wo_version = 1
}

variable "radius_secret" {
  type      = string
  sensitive = true
}

resource "testudo_radius_server" "corp" {
  name            = "corp-radius"
  servers         = ["10.0.0.11:1812", "10.0.0.12:1812"]
  credential      = testudo_credential.radius.id
  group_attribute = "Filter-Id"
}
