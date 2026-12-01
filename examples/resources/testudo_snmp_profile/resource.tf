# How Testudo polls network devices: SNMPv3 with authentication and
# privacy, the passwords from the credentials of the testudo_snmp_user
# example. Note that version here is the SNMP version.
resource "testudo_snmp_profile" "v3" {
  name            = "switches-v3"
  version         = "v3"
  username        = "testudo"
  security_level  = "authPriv"
  auth_protocol   = "SHA-256"
  priv_protocol   = "AES"
  auth_credential = testudo_credential.snmp_auth.id
  priv_credential = testudo_credential.snmp_priv.id
}
