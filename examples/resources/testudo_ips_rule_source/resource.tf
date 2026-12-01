# A Suricata rule set. A source that needs a key names a credential; its
# value never reaches state.
resource "testudo_ips_rule_source" "et_open" {
  name    = "et-open"
  url     = "https://rules.emergingthreats.net/open/suricata-7.0/emerging.rules.tar.gz"
  refresh = "24h"
  license = "MIT"
  enabled = true
}
