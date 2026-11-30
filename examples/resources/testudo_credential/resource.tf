# A credential holds a secret other objects use. Its value is write-only
# (Terraform 1.11 or later): it goes to Testudo's secret store and is never
# stored in Terraform's state or plan. Pass it in from a sensitive variable
# or another secret source.
variable "branch_psk" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "branch_psk" {
  name     = "branch-psk"
  type     = "psk"
  value_wo = var.branch_psk
  # Terraform cannot see a write-only value change: raise this number to
  # send a new value.
  value_wo_version = 1
}

# An account for an API that takes basic authentication.
variable "ldap_bind_password" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "ldap_bind" {
  name             = "ldap-bind"
  type             = "basic"
  username         = "CN=testudo,OU=Services,DC=example,DC=org"
  value_wo         = var.ldap_bind_password
  value_wo_version = 1
}
