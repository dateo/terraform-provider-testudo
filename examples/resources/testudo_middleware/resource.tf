# Compress answers on the way out.
resource "testudo_middleware" "compress" {
  name = "compress"
  type = "compress"
}
