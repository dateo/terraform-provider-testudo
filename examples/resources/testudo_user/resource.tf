# A local user. The password is write-only (Terraform 1.11 or later): it
# goes to Testudo's secret store and never into state; raise
# password_wo_version to send a new one.
variable "bob_password" {
  type      = string
  sensitive = true
}

resource "testudo_user" "bob" {
  name                = "bob"
  username            = "bob"
  source              = "local"
  groups              = [testudo_group.netops.id]
  password_wo         = var.bob_password
  password_wo_version = 1
}

# A user who signs in through the directory: no password here.
resource "testudo_user" "carol" {
  name     = "carol"
  username = "carol"
  source   = "ldap"
  groups   = [testudo_group.netops.id]
}
