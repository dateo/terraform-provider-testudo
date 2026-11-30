# PPPoE over the uplink. The password is a credential.
variable "pppoe_password" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "pppoe" {
  name             = "isp-pppoe"
  type             = "password"
  value_wo         = var.pppoe_password
  value_wo_version = 1
}

resource "testudo_pppoe" "isp" {
  name          = "isp"
  scope         = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  device        = "ppp0"
  parent        = testudo_interface.uplink_a.id
  username      = "customer@isp.example"
  credential    = testudo_credential.pppoe.id
  default_route = true
  enabled       = true
}
