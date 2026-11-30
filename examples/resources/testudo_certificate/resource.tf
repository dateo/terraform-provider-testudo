# Issued by Testudo's own authority: Testudo makes the key and the
# certificate; the key stays in its secret store.
resource "testudo_certificate" "intranet" {
  name    = "intranet"
  source  = "internal_ca"
  domains = ["intranet.example.org"]
}

# From Let's Encrypt: Testudo obtains and renews it.
resource "testudo_certificate" "www" {
  name      = "www"
  source    = "acme"
  domains   = ["www.example.org"]
  email     = "hostmaster@example.org"
  challenge = "http-01"
}

# Imported with its private key. The key is write-only (Terraform 1.11 or
# later): it goes to Testudo's secret store once, when the certificate is
# created, and never into state. New names or a new chain replace it.
variable "shop_key_pem" {
  type      = string
  sensitive = true
}

resource "testudo_certificate" "shop" {
  name       = "shop"
  source     = "import"
  domains    = ["shop.example.org"]
  chain_pem  = file("${path.module}/shop-chain.pem")
  key_pem_wo = var.shop_key_pem
}
