# A peer is known by its public key only. Make the key pair on the device
# (wg genkey | tee private.key | wg pubkey); the private key never leaves
# it, and Terraform never sees it.
resource "testudo_wg_peer" "laptop" {
  name        = "alice-laptop"
  scope       = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  tunnel      = testudo_wg_tunnel.office.id
  public_key  = "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="
  allowed_ips = ["10.99.0.10/32"]
  keepalive   = 25
  enabled     = true
}
