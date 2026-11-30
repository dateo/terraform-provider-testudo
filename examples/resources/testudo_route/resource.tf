# A route goes through one gateway, or through a gateway group.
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
  gateway_group = "internet"
  enabled       = true
}
