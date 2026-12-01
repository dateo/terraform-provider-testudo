# A threat intelligence feed of addresses, fetched daily.
resource "testudo_intel_source" "drop" {
  name     = "spamhaus-drop"
  importer = "spamhaus-drop"
  url      = "https://www.spamhaus.org/drop/drop_v4.json"
  refresh  = "24h"
  category = "attacker"
  enabled  = true
}

# Addresses kept by hand.
resource "testudo_intel_source" "own" {
  name      = "own-blocklist"
  importer  = "addresses"
  transport = "local"
  entries   = ["203.0.113.66", "203.0.113.0/28"]
  category  = "attacker"
  enabled   = true
}
