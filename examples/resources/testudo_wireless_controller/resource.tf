# Read the access points from a UniFi controller. Its password is a
# credential.
variable "unifi_password" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "unifi" {
  name             = "unifi"
  type             = "password"
  value_wo         = var.unifi_password
  value_wo_version = 1
}

resource "testudo_wireless_controller" "unifi" {
  name                = "unifi"
  type                = "unifi"
  url                 = "https://unifi.example.org:8443"
  username            = "testudo"
  password_credential = testudo_credential.unifi.id
  enabled             = true
}
