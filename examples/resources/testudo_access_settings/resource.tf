# The pools virtual addresses of access resources come from. Testudo makes
# these settings itself for the first resource reached by a virtual
# address; import them then instead of creating another:
#   terraform import testudo_access_settings.pools <id>
resource "testudo_access_settings" "pools" {
  name            = "access"
  virtual_pool_v4 = "100.64.0.0/16"
  virtual_pool_v6 = "fd00:7e5:7d0::/64"
}
