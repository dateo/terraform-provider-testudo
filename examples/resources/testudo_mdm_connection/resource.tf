# Lets access workflows ask Microsoft Intune about a device's compliance.
# The app registration's client secret is a credential of type password.
variable "intune_client_secret" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "intune" {
  name             = "intune"
  type             = "password"
  value_wo         = var.intune_client_secret
  value_wo_version = 1
}

resource "testudo_mdm_connection" "intune" {
  name       = "intune"
  type       = "intune"
  tenant_id  = "00000000-0000-4000-8000-0000000000a1"
  client_id  = "00000000-0000-4000-8000-0000000000b2"
  credential = testudo_credential.intune.id
  enabled    = true
}
