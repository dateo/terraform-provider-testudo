# A host is one machine: its addresses (single addresses, networks or
# ranges), and optionally its MAC address and DNS names.
resource "testudo_host" "web1" {
  name      = "web1"
  addresses = ["192.0.2.10", "2001:db8::10"]
  mac       = "02:00:5e:10:00:01"
  tags      = ["web"]
}

resource "testudo_host" "office_printers" {
  name      = "office-printers"
  addresses = ["10.20.99.10-10.20.99.30"]
}
