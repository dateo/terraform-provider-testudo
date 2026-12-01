# A TACACS+ server for administrator logins; the shared secret is a
# credential (testudo_credential.radius from the RADIUS example).
resource "testudo_tacacs_server" "corp" {
  name       = "corp-tacacs"
  servers    = ["10.0.0.21:49"]
  credential = testudo_credential.radius.id
}
