# A record with an address of its own.
resource "testudo_dns_record" "printer" {
  name  = "printer"
  host  = "printer.lan.example.org"
  type  = "A"
  value = "10.20.0.50"
  ttl   = 300
}

# A record that publishes a host: its addresses follow the host.
resource "testudo_dns_record" "www" {
  name        = "www"
  host        = "www.lan.example.org"
  type        = "A"
  target_host = testudo_host.web1.id
}

resource "testudo_dns_record" "intranet" {
  name  = "intranet"
  host  = "intranet.lan.example.org"
  type  = "CNAME"
  value = "www.lan.example.org"
}
