# A group gives its members roles; mappings take members from an identity
# provider's groups.
resource "testudo_group" "netops" {
  name  = "netops"
  roles = [testudo_role.firewall_editors.id]
}
