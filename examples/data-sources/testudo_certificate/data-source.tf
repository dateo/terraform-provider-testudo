# Look up one object by name (or by id). The private key is never shown.
data "testudo_certificate" "example" {
  name = "example"
}
