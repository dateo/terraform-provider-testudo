# Older firmware on these switches is a finding of the network checks.
resource "testudo_firmware_baseline" "c9300" {
  name            = "catalyst-9300"
  vendor          = "Cisco"
  models          = "C9300-*"
  minimum_version = "17.9.4"
  end_of_support  = "2030-12-31"
}
