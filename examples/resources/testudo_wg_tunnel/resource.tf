# A WireGuard tunnel for people's devices. Testudo makes its private key in
# the node's secret store when the tunnel is created; Terraform only ever
# sees the public key, which clients need.
resource "testudo_zone" "vpn" {
  name           = "vpn"
  default_action = "drop"
}

resource "testudo_wg_tunnel" "office" {
  name          = "office"
  device        = "wg0"
  scope         = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  mode          = "road_warrior"
  zone          = testudo_zone.vpn.id
  addresses     = ["10.99.0.1/24"]
  listen_port   = 51820
  endpoint      = "vpn.example.org:51820"
  dns           = ["10.99.0.1"]
  client_routes = ["10.20.0.0/16"]
  enabled       = true
}

output "office_public_key" {
  value = testudo_wg_tunnel.office.public_key
}
