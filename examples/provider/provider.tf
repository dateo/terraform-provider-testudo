terraform {
  required_providers {
    testudo = {
      source = "dateo/testudo"
    }
  }
}

# Every setting can come from the environment instead:
# TESTUDO_ENDPOINT, TESTUDO_TOKEN and TESTUDO_INSECURE.
provider "testudo" {
  endpoint    = "https://fw.example.net:8443"
  token       = var.testudo_token
  ca_cert_pem = file("${path.module}/testudo-ca.pem")
}

variable "testudo_token" {
  type      = string
  sensitive = true
}
