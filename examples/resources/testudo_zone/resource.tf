# A zone groups interfaces and tunnels that share a trust level. Traffic
# entering from it that no rule matches gets default_action.
resource "testudo_zone" "lan" {
  name           = "lan"
  description    = "Office clients"
  default_action = "drop"
  intra_zone     = true
  anti_spoof     = true

  labels = {
    owner = "network-team"
  }
}

resource "testudo_zone" "dmz" {
  name           = "dmz"
  default_action = "drop"
}
