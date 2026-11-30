# An existing PKI, by its CA certificate: Testudo trusts what it issued.
resource "testudo_certificate_authority" "corp" {
  name      = "corp-root"
  source    = "external"
  chain_pem = file("${path.module}/corp-root.pem")
  ocsp      = true
  ocsp_url  = "http://pki.example.org/ocsp"
}
