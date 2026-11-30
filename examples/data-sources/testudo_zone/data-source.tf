# Look up a zone made outside Terraform, by name or by id.
data "testudo_zone" "wan" {
  name = "wan"
}

resource "testudo_filter_rule" "wan_https_in" {
  name       = "wan-https-in"
  action     = "accept"
  protocol   = "tcp"
  from_zones = [data.testudo_zone.wan.id]
  to_zones   = ["this-firewall"]
}
