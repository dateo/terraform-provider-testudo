# A site-to-site IPsec tunnel. Its pre-shared key is a credential: the key
# goes to Testudo's secret store and never into Terraform's state.
variable "branch_psk" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "branch_psk" {
  name             = "branch-psk"
  type             = "psk"
  value_wo         = var.branch_psk
  value_wo_version = 1
}

resource "testudo_ipsec_tunnel" "branch" {
  name            = "branch-office"
  device          = "ipsec0"
  scope           = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  interface_id    = 10
  credential      = testudo_credential.branch_psk.id
  remote_address  = "203.0.113.10"
  remote_networks = ["10.80.0.0/16"]
  local_networks  = ["10.20.0.0/16"]
  start_action    = "start"
  enabled         = true
}
