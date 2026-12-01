# An SNMPv3 user the agent answers. Its passwords are credentials: they
# stay in Testudo's secret store and never reach state.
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

resource "testudo_snmp_user" "monitoring" {
  name            = "monitoring"
  username        = "monitoring"
  auth_credential = testudo_credential.snmp_auth.id
  priv_credential = testudo_credential.snmp_priv.id
}
