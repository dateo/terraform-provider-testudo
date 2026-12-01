# DNS, time and the sign-in notice for every node; one node can have its
# own (scope = "node:<id>"), and the narrowest applies.
resource "testudo_node_settings" "all" {
  name           = "all-nodes"
  dns_mode       = "custom"
  dns_servers    = ["10.20.0.53", "10.20.0.54"]
  search_domains = ["corp.example.org"]
  ntp_mode       = "custom"
  ntp_servers    = ["ntp1.corp.example.org", "ntp2.corp.example.org"]
  time_zone      = "Europe/Berlin"
  login_notice   = "Authorised use only. Activity is logged."
}
