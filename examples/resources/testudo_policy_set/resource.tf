# Rules for a web server, written once. An instance places them between
# zones (testudo_policy_set_instance).
resource "testudo_policy_set" "web" {
  name = "web-server"
  tags = ["web"]
  rules = [
    { name = "https", action = "accept", protocol = "tcp", ports = ["443"] },
    { name = "http", action = "accept", protocol = "tcp", ports = ["80"] },
    { name = "ssh", action = "drop", protocol = "tcp", ports = ["22"], log = true },
  ]
}
