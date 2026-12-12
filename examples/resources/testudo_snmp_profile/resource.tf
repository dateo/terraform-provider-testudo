# How switches and routers are polled: SNMPv3 with authentication and
# privacy. The passwords are credentials of type password.
variable "snmp_auth_password" {
  type      = string
  sensitive = true
}

variable "snmp_priv_password" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "snmp_auth" {
  name             = "snmp-auth"
  type             = "password"
  value_wo         = var.snmp_auth_password
  value_wo_version = 1
}

resource "testudo_credential" "snmp_priv" {
  name             = "snmp-priv"
  type             = "password"
  value_wo         = var.snmp_priv_password
  value_wo_version = 1
}

resource "testudo_snmp_profile" "v3" {
  name            = "netops-v3"
  snmp_version    = "v3"
  username        = "testudo"
  auth_protocol   = "SHA-256"
  auth_credential = testudo_credential.snmp_auth.id
  priv_protocol   = "AES"
  priv_credential = testudo_credential.snmp_priv.id
}
