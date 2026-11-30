# A route goes through one gateway, or through a gateway group. Name the
# group through a gateway's attribute: Testudo refuses a group no gateway
# belongs to yet, and the reference makes Terraform create the gateway
# first.
resource "testudo_route" "branch" {
  name        = "branch-office"
  destination = "10.60.0.0/16"
  gateway     = testudo_gateway.isp_a.id
  metric      = 100
  enabled     = true
}

resource "testudo_route" "default" {
  name          = "default"
  destination   = "0.0.0.0/0"
  gateway_group = testudo_gateway.isp_a.group
  enabled       = true
}
