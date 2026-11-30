# A site-to-site IPsec tunnel. The pre-shared key is a Testudo credential,
# set in the console; Terraform names it by id and never sees the key.
variable "branch_psk_credential_id" {
  type        = string
  description = "The id of the credential that holds the tunnel's pre-shared key."
}

resource "testudo_ipsec_tunnel" "branch" {
  name            = "branch-office"
  device          = "ipsec0"
  scope           = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  interface_id    = 10
  credential      = var.branch_psk_credential_id
  remote_address  = "203.0.113.10"
  remote_networks = ["10.80.0.0/16"]
  local_networks  = ["10.20.0.0/16"]
  start_action    = "start"
  enabled         = true
}
