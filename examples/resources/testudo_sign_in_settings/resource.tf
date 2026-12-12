# Everyone who signs in locally or through LDAP needs a one-time code from
# Testudo; the OIDC provider asks for its own second factor. There is at
# most one sign-in settings object.
resource "testudo_sign_in_settings" "this" {
  name        = "sign-in"
  require_mfa = true
  mfa_sources = ["local", "ldap"]
}
