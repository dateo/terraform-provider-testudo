# Send firewall, alert and audit logs to a SIEM over TLS.
resource "testudo_log_export" "siem" {
  name        = "siem"
  address     = "siem.example.org:6514"
  transport   = "tls"
  server_name = "siem.example.org"
  format      = "rfc5424"
  categories  = ["firewall", "alerts", "audit"]
  enabled     = true
}
