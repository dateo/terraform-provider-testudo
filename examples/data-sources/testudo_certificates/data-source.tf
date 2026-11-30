# Every certificate, with when it expires.
data "testudo_certificates" "all" {}

output "expiry" {
  value = { for c in data.testudo_certificates.all.items : c.name => c.not_after }
}
