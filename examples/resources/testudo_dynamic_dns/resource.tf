# Keep a name pointed at the uplink's address, by RFC 2136 with a TSIG key
# held in a credential (provider is dns_provider here: Terraform reserves
# "provider").
variable "tsig_secret" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "tsig" {
  name             = "home-tsig"
  type             = "basic"
  username         = "gw-key"
  value_wo         = var.tsig_secret
  value_wo_version = 1
}

resource "testudo_dynamic_dns" "home" {
  name           = "home"
  dns_provider   = "rfc2136"
  server         = "ns1.example.org"
  zone           = "home.example.org"
  hostnames      = ["gw.home.example.org"]
  tsig_algorithm = "hmac-sha256"
  credential     = testudo_credential.tsig.id
  address_from   = "interface"
  interface      = testudo_interface.uplink_a.id
  enabled        = true
}
