# Sign-in through a SAML identity provider. Testudo fetches its metadata
# daily and takes it only when signed by idp_metadata_signer.
resource "testudo_saml_provider" "corp" {
  name                = "corp-saml"
  console_url         = "https://fw.example.org"
  idp_metadata_url    = "https://login.example.org/saml/metadata"
  idp_metadata_signer = file("${path.module}/idp-metadata-signer.pem")
}
