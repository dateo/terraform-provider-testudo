# Time for the LAN, taken from the public pool.
resource "testudo_ntp_service" "lan" {
  name       = "lan"
  pools      = ["0.pool.ntp.org", "1.pool.ntp.org"]
  interfaces = [testudo_interface.lan.id]
  allow_from = ["10.20.0.0/16"]
  enabled    = true
}
