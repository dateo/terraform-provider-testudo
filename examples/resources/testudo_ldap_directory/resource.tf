# Active Directory over LDAPS. The bind password is a credential: it lives
# in Testudo's secret store, not in the directory object or in state.
resource "testudo_credential" "ad_bind" {
  name             = "ad-bind"
  type             = "password"
  value_wo         = var.ad_bind_password
  value_wo_version = 1
}

variable "ad_bind_password" {
  type      = string
  sensitive = true
}

resource "testudo_ldap_directory" "ad" {
  name            = "corp-ad"
  url             = "ldaps://dc1.corp.example.org"
  bind_dn         = "CN=testudo,OU=Services,DC=corp,DC=example,DC=org"
  user_base       = "OU=People,DC=corp,DC=example,DC=org"
  group_base      = "OU=Groups,DC=corp,DC=example,DC=org"
  group_attribute = "memberOf"
  nested_groups   = true
  credential      = testudo_credential.ad_bind.id
}
