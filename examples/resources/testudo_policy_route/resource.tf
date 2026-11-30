# Traffic with firewall mark 42 (set by a filter rule's mark) leaves through
# the internet gateway group, using its own routing table.
resource "testudo_policy_route" "marked" {
  name          = "marked-traffic"
  mark          = 42
  table         = 200
  gateway_group = testudo_gateway.isp_a.group
  enabled       = true
}
