# guacd on the appliance, on loopback: grants open their SSH and RDP
# sessions in Testudo's console, recorded and kept for 30 days.
resource "testudo_remote_gateway" "appliance" {
  name           = "appliance"
  mode           = "managed"
  recording      = true
  retention_days = 30
}

# Or a Guacamole of your own: Testudo copies a resource's template
# connection there for each grant.
variable "guacamole_api_password" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "guacamole_api" {
  name             = "guacamole-api"
  type             = "password"
  value_wo         = var.guacamole_api_password
  value_wo_version = 1
}

resource "testudo_remote_gateway" "guacamole" {
  name           = "guacamole"
  mode           = "external"
  url            = "https://guac.corp.example/guacamole"
  api_user       = "testudo"
  api_credential = testudo_credential.guacamole_api.id
}
