resource "testudo_zone" "wan" {
  name           = "wan"
  default_action = "drop"
}

# Forward HTTPS arriving on the WAN zone to a web server. A translation to
# a host takes the host's single address.
resource "testudo_nat_rule" "https_in" {
  name           = "https-in"
  type           = "dnat"
  protocol       = "tcp"
  zone           = testudo_zone.wan.id
  port           = "443"
  translate_host = testudo_host.web1.id
  translate_port = "8443"
  enabled        = true
}

# Hide the office network behind the WAN address.
resource "testudo_nat_rule" "office_out" {
  name        = "office-out"
  type        = "masquerade"
  protocol    = "any"
  zone        = testudo_zone.wan.id
  source_nets = ["10.20.0.0/16"]
  enabled     = true
}
