# Who may ask for the resource, for how long, and whether someone approves.
resource "testudo_access_policy" "web1_ssh" {
  name              = "netops-web1-ssh"
  resource          = testudo_access_resource.web1_ssh.id
  users             = [testudo_user.bob.id]
  max_duration      = "1h"
  requires_approval = true
}
