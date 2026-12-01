# How the cluster switches node fw2 off when it stops answering: its
# Redfish controller. The password is a credential.
variable "bmc_password" {
  type      = string
  sensitive = true
}

variable "fw2_node_id" {
  type = string
}

resource "testudo_credential" "bmc" {
  name             = "fw2-bmc"
  type             = "password"
  value_wo         = var.bmc_password
  value_wo_version = 1
}

resource "testudo_fence_device" "fw2" {
  name       = "fw2-bmc"
  node       = var.fw2_node_id
  type       = "redfish"
  address    = "https://10.20.0.42"
  username   = "fence"
  credential = testudo_credential.bmc.id
  action     = "off"
  enabled    = true
}
