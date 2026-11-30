resource "testudo_interface" "uplink_a" {
  name    = "uplink-a"
  device  = "eth2"
  scope   = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  enabled = true
}

resource "testudo_interface" "uplink_b" {
  name    = "uplink-b"
  device  = "eth3"
  scope   = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  enabled = true
}

resource "testudo_bond" "uplink" {
  name        = "uplink"
  device      = "bond0"
  scope       = "node:3f2c9e5e-7a41-4c1e-9a55-0d6f1b2c4e10"
  mode        = "802.3ad"
  members     = [testudo_interface.uplink_a.id, testudo_interface.uplink_b.id]
  lacp_rate   = "fast"
  hash_policy = "layer3+4"
  miimon      = 100
  enabled     = true
}
