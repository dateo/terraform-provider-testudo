// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6d of #9: security and intelligence
// (ips_policy, ips_rule_source, intel_source, check_exception, policy_set,
// policy_set_instance). A rule source's or intel source's token is a secret
// Testudo holds (hidden); a source that needs one names a credential.

// TestAccIPSAndIntel: a rule source, a local intelligence source and an
// IPS policy over a zone. Sources are global only; they are left disabled
// (enabled unset) so the target neither fetches the rule source nor blocks
// the listed address. Suricata is not in the test image, so the policy
// belongs to a node made for the test: stored and checked, never applied.
func TestAccIPSAndIntel(t *testing.T) {
	accNeeds(t, "ips_policy", "ips_rule_source", "intel_source")
	node := accForeignNode(t)
	zone, rules, intel, ips := accName("dmz"), accName("rules"), accName("intel"), accName("ips")
	cfg := func(mode, refresh, entry string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "dmz" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_ips_rule_source" "et" {
  name    = %[2]q
  url     = "https://rules.example.org/emerging.rules.tar.gz"
  refresh = %[7]q
  license = "MIT"
}

resource "testudo_intel_source" "blocklist" {
  name       = %[3]q
  importer   = "addresses"
  transport  = "local"
  entries    = [%[8]q]
  category   = "attacker"
  confidence = 80
}

resource "testudo_ips_policy" "dmz" {
  name              = %[4]q
  scope             = %[5]q
  mode              = %[6]q
  zones             = [testudo_zone.dmz.id]
  rule_sources      = [testudo_ips_rule_source.et.id]
  drop              = ["classtype:trojan-activity"]
  threat_categories = ["c2", "malware"]
  home_nets         = ["198.51.100.0/24"]
  enabled           = true
}
`, zone, rules, intel, ips, node, mode, refresh, entry))
	}
	resource.Test(t, accLifecycle(t,
		cfg("ids", "24h", "198.51.100.66"),
		cfg("ips", "12h", "198.51.100.67"),
		[]string{"testudo_ips_policy.dmz", "testudo_ips_rule_source.et", "testudo_intel_source.blocklist"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckTypeSetElemAttrPair("testudo_ips_policy.dmz", "zones.*", "testudo_zone.dmz", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_ips_policy.dmz", "rule_sources.*", "testudo_ips_rule_source.et", "id"),
			resource.TestCheckResourceAttr("testudo_intel_source.blocklist", "entries.0", "198.51.100.66"),
			resource.TestCheckNoResourceAttr("testudo_ips_rule_source.et", "token"),
			accCheckNoSecretsInState(),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ips_policy.dmz", "mode", "ips"),
			resource.TestCheckResourceAttr("testudo_ips_rule_source.et", "refresh", "12h"),
			resource.TestCheckResourceAttr("testudo_intel_source.blocklist", "entries.0", "198.51.100.67"),
		),
	))
}

// TestAccPolicySet: a set of rules and an instance that places it between
// two zones for one host.
func TestAccPolicySet(t *testing.T) {
	accNeeds(t, "policy_set", "policy_set_instance")
	lan, dmz, web, set, inst := accName("lan"), accName("dmz"), accName("web"), accName("set"), accName("inst")
	cfg := func(port string, seq int) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "lan" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_zone" "dmz" {
  name           = %[2]q
  default_action = "drop"
}

resource "testudo_host" "web" {
  name      = %[3]q
  addresses = ["198.51.100.80"]
}

resource "testudo_policy_set" "web" {
  name = %[4]q
  tags = ["web"]
  rules = [
    { name = "https", action = "accept", protocol = "tcp", ports = [%[6]q], log = true },
    { name = "ssh", action = "drop", protocol = "tcp", ports = ["22"] },
  ]
}

resource "testudo_policy_set_instance" "web" {
  name        = %[5]q
  set         = testudo_policy_set.web.id
  from_zones  = [testudo_zone.lan.id]
  to_zones    = [testudo_zone.dmz.id]
  destination = [testudo_host.web.id]
  sequence    = %[7]d
  enabled     = true
}
`, lan, dmz, web, set, inst, port, seq))
	}
	resource.Test(t, accLifecycle(t,
		cfg("443", 100),
		cfg("8443", 200),
		[]string{"testudo_policy_set.web", "testudo_policy_set_instance.web"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_policy_set.web", "rules.#", "2"),
			resource.TestCheckResourceAttr("testudo_policy_set.web", "rules.0.ports.0", "443"),
			resource.TestCheckResourceAttrPair("testudo_policy_set_instance.web", "set", "testudo_policy_set.web", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_policy_set_instance.web", "destination.*", "testudo_host.web", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_policy_set.web", "rules.0.ports.0", "8443"),
			resource.TestCheckResourceAttr("testudo_policy_set_instance.web", "sequence", "200"),
		),
	))
}

// TestAccCheckException: an accepted finding of the network checks, until
// a date.
func TestAccCheckException(t *testing.T) {
	accNeeds(t, "check_exception")
	name := accName("exc")
	cfg := func(reason string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_check_exception" "printer" {
  name    = %q
  check   = "unknown-mac"
  subject = "02:00:5e:10:00:77"
  reason  = %q
  until   = "2030-01-01T00:00:00Z"
}
`, name, reason))
	}
	resource.Test(t, accLifecycle(t,
		cfg("the printer in the lab, not in the inventory yet"),
		cfg("the printer in the lab, ordered"),
		[]string{"testudo_check_exception.printer"},
		resource.TestCheckResourceAttr("testudo_check_exception.printer", "check", "unknown-mac"),
		resource.TestCheckResourceAttr("testudo_check_exception.printer", "reason", "the printer in the lab, ordered"),
	))
}
