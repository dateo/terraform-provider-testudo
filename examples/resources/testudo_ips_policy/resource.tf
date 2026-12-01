# Inline intrusion prevention for traffic from or to the DMZ, with the
# rule set from the testudo_ips_rule_source example (testudo_zone.dmz is
# in the testudo_zone example).
resource "testudo_ips_policy" "dmz" {
  name              = "dmz"
  mode              = "ips"
  zones             = [testudo_zone.dmz.id]
  rule_sources      = [testudo_ips_rule_source.et_open.id]
  drop              = ["classtype:trojan-activity", "classtype:attempted-admin"]
  threat_categories = ["c2", "malware", "phishing"]
  fail_closed       = true
  enabled           = true
}
