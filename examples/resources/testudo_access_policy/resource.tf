# Who may ask for the resource, who approves, and for how long: a workflow
# of steps that starts with who and ends with grant.
resource "testudo_access_policy" "web1_ssh" {
  name     = "netops-web1-ssh"
  resource = testudo_access_resource.web1_ssh.id
  steps = [
    { type = "who", users = [testudo_user.bob.id] },
    { type = "second_factor" },
    { type = "approval" },
    { type = "grant", max_duration = "1h" },
  ]
}
