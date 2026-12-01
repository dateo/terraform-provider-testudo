# Sign-in through an OpenID Connect identity provider. The client secret is
# write-only (Terraform 1.11 or later): the provider stores it on the node
# by POST /oidc/client-secret and only the entry's name reaches the
# provider object, never state. Raise secret_wo_version to rotate it.
# Leave both out for a public client (PKCE is always used).
variable "oidc_client_secret" {
  type      = string
  sensitive = true
}

resource "testudo_oidc_provider" "corp" {
  name              = "corp-idp"
  issuer            = "https://login.example.org/realms/corp"
  client_id         = "testudo"
  redirect_url      = "https://fw.example.org/oidc/callback"
  scopes            = ["openid", "profile", "email", "groups"]
  username_claim    = "preferred_username"
  groups_claim      = "groups"
  secret_wo         = var.oidc_client_secret
  secret_wo_version = 1
}
