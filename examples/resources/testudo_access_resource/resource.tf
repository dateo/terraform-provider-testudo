# Something people ask for access to: SSH to a server.
resource "testudo_access_resource" "web1_ssh" {
  name        = "web1-ssh"
  type        = "network"
  protocol    = "tcp"
  ports       = "22"
  target_host = testudo_host.web1.id
  reach       = "direct"
}
