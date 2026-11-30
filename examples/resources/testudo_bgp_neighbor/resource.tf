# A BGP session with the upstream. A session password lives in a credential
# (session_credential).
resource "testudo_bgp_neighbor" "isp" {
  name          = "isp"
  scope         = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  address       = "198.51.100.254"
  local_as      = 64512
  remote_as     = 64500
  announce      = ["203.0.113.0/24"]
  update_source = testudo_interface.lan.id
  bfd           = true
  enabled       = true
}
