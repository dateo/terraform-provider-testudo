# Network access control at the HQ site (testudo_site data source):
# certificates and MAC authentication, watched before it is enforced.
data "testudo_site" "hq" {
  name = "hq"
}

resource "testudo_nac_settings" "hq" {
  name           = "hq"
  scope          = "site:${data.testudo_site.hq.id}"
  enabled        = true
  eap_tls        = true
  mab            = true
  default_mode   = "monitor"
  fail_mode      = "defaults"
  reauthenticate = "8h"
}
