# The web server rules (testudo_policy_set.web) from the LAN to a host in
# the DMZ (the zones are in the testudo_zone example).
resource "testudo_host" "shop" {
  name      = "shop"
  addresses = ["198.51.100.80"]
}

resource "testudo_policy_set_instance" "shop" {
  name        = "shop-web"
  set         = testudo_policy_set.web.id
  from_zones  = [testudo_zone.lan.id]
  to_zones    = [testudo_zone.dmz.id]
  destination = [testudo_host.shop.id]
  sequence    = 100
  enabled     = true
}
