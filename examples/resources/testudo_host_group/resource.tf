# Host groups collect hosts and other host groups, for rules to name.
resource "testudo_host_group" "web" {
  name        = "web"
  description = "Public web servers"
  members     = [testudo_host.web1.id]
}
