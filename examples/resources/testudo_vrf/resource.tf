# A VRF is a separate routing table; its name becomes a kernel device, so
# it has at most 15 characters.
resource "testudo_vrf" "mgmt" {
  name     = "mgmt"
  table    = 100
  networks = ["10.99.0.0/16"]
}
