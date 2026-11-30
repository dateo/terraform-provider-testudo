# A role is a set of permissions: <area>:read or <area>:write, or finer
# <resource>:<action>. Built-in roles (admin, operator, read-only) are
# read-only; look them up with the testudo_role data source.
resource "testudo_role" "firewall_editors" {
  name        = "firewall-editors"
  description = "Edit the firewall, read everything else"
  permissions = ["*:read", "firewall:write", "objects:write"]
}
