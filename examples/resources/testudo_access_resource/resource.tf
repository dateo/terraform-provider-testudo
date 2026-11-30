# Something people ask for access to: SSH to a server, reached directly at
# its address.
resource "testudo_access_resource" "web1_ssh" {
  name     = "web1-ssh"
  type     = "network"
  protocol = "tcp"
  ports    = "22"
  target   = "10.20.0.11"
  reach    = "direct"
}

# A host as the target is reached by a virtual address instead.
resource "testudo_access_resource" "web1_http" {
  name        = "web1-http"
  type        = "network"
  protocol    = "tcp"
  ports       = "80"
  target_host = testudo_host.web1.id
  reach       = "virtual"
}
