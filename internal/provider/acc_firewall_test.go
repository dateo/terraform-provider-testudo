// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// Acceptance tests for group 1 of #9: firewall and NAT (host, host_group,
// service, service_group, geo_region, nat_rule, firewall_policy). Each
// test creates, imports, updates and destroys; values are spelled the way
// Testudo stores them, so a normalisation would show as a failure.

// accLifecycle is the step list every kind runs: create, import, update in
// place. update is the configuration after the change. An import has no
// write-only version (it is Terraform's own count), so those are ignored.
func accLifecycle(t *testing.T, create, update string, address []string, checkCreate, checkUpdate resource.TestCheckFunc) resource.TestCase {
	steps := []resource.TestStep{{Config: create, Check: resource.ComposeAggregateTestCheckFunc(checkCreate, accCheckNothingPending(t))}}
	for _, a := range address {
		steps = append(steps, resource.TestStep{
			ResourceName: a, ImportState: true, ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{"timeouts", "secret_wo_version"},
		})
	}
	var checks []plancheck.PlanCheck
	for _, a := range address {
		checks = append(checks, plancheck.ExpectResourceAction(a, plancheck.ResourceActionUpdate))
	}
	steps = append(steps, resource.TestStep{
		Config:           update,
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: checks},
		Check:            resource.ComposeAggregateTestCheckFunc(checkUpdate, accCheckNothingPending(t)),
	})
	return resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps:                    steps,
	}
}

func TestAccHostAndGroup(t *testing.T) {
	host, group := accName("host"), accName("hosts")
	cfg := func(addresses, desc string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_host" "h" {
  name      = %q
  addresses = %s
  mac       = "02:00:5e:10:00:01"
  tags      = ["web"]
}

resource "testudo_host_group" "g" {
  name        = %q
  description = %q
  members     = [testudo_host.h.id]
}
`, host, addresses, group, desc))
	}
	resource.Test(t, accLifecycle(t,
		cfg(`["192.0.2.10", "2001:db8::10"]`, "web servers"),
		cfg(`["192.0.2.10", "192.0.2.20-192.0.2.29", "2001:db8::10"]`, "web servers, more"),
		[]string{"testudo_host.h", "testudo_host_group.g"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_host.h", "addresses.#", "2"),
			resource.TestCheckResourceAttr("testudo_host.h", "mac", "02:00:5e:10:00:01"),
			resource.TestCheckTypeSetElemAttrPair("testudo_host_group.g", "members.*", "testudo_host.h", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_host.h", "addresses.1", "192.0.2.20-192.0.2.29"),
			resource.TestCheckResourceAttr("testudo_host_group.g", "description", "web servers, more"),
		),
	))
}

func TestAccServiceAndGroup(t *testing.T) {
	svc, group := accName("svc"), accName("svcs")
	cfg := func(ports string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_service" "s" {
  name     = %q
  protocol = "tcp"
  ports    = %s
}

resource "testudo_service_group" "g" {
  name    = %q
  members = [testudo_service.s.id]
  tags    = ["web"]
}
`, svc, ports, group))
	}
	resource.Test(t, accLifecycle(t,
		cfg(`["443"]`),
		cfg(`["443", "8000-8100"]`),
		[]string{"testudo_service.s"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_service.s", "ports.0", "443"),
			resource.TestCheckTypeSetElemAttrPair("testudo_service_group.g", "members.*", "testudo_service.s", "id"),
		),
		resource.TestCheckResourceAttr("testudo_service.s", "ports.1", "8000-8100"),
	))
}

func TestAccGeoRegion(t *testing.T) {
	name := accName("region")
	cfg := func(countries string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_geo_region" "r" {
  name      = %q
  countries = %s
}
`, name, countries))
	}
	resource.Test(t, accLifecycle(t,
		cfg(`["DE", "AT"]`),
		cfg(`["DE", "AT", "CH"]`),
		[]string{"testudo_geo_region.r"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_geo_region.r", "countries.#", "2"),
			// Testudo leaves built_in out for regions people made (omitempty).
			resource.TestCheckNoResourceAttr("testudo_geo_region.r", "built_in"),
		),
		resource.TestCheckResourceAttr("testudo_geo_region.r", "countries.2", "CH"),
	))
}

// TestAccNATRule covers a port forward to a host (dnat) and masquerading
// out of a zone, which reference host and zone.
func TestAccNATRule(t *testing.T) {
	zone, host, fwd, masq := accName("wan"), accName("web"), accName("fwd"), accName("masq")
	cfg := func(port string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "wan" {
  name           = %q
  default_action = "drop"
}

resource "testudo_host" "web" {
  name      = %q
  addresses = ["192.0.2.80"]
}

resource "testudo_nat_rule" "fwd" {
  name           = %q
  type           = "dnat"
  protocol       = "tcp"
  zone           = testudo_zone.wan.id
  port           = %q
  translate_host = testudo_host.web.id
  translate_port = "8080"
  enabled        = true
}

resource "testudo_nat_rule" "masq" {
  name        = %q
  type        = "masquerade"
  protocol    = "any"
  zone        = testudo_zone.wan.id
  source_nets = ["10.20.0.0/16"]
  enabled     = true
}
`, zone, host, fwd, port, masq))
	}
	resource.Test(t, accLifecycle(t,
		cfg("443"),
		cfg("8443"),
		[]string{"testudo_nat_rule.fwd"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_nat_rule.fwd", "translate_host", "testudo_host.web", "id"),
			resource.TestCheckResourceAttrPair("testudo_nat_rule.masq", "zone", "testudo_zone.wan", "id"),
			resource.TestCheckResourceAttr("testudo_nat_rule.masq", "source_nets.0", "10.20.0.0/16"),
		),
		resource.TestCheckResourceAttr("testudo_nat_rule.fwd", "port", "8443"),
	))
}

// TestAccFirewallPolicy manages the policy of the global scope. There is
// one per scope, so this needs a fresh target (scripts/testenv.sh up).
func TestAccFirewallPolicy(t *testing.T) {
	zone, policy := accName("mgmt"), accName("policy")
	cfg := func(timeout string, tcp string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "mgmt" {
  name           = %q
  default_action = "drop"
}

resource "testudo_firewall_policy" "p" {
  name                    = %q
  allow_established       = true
  allow_loopback          = true
  allow_icmp              = true
  drop_invalid            = true
  management_zones        = [testudo_zone.mgmt.id]
  allow_tcp_ports         = %s
  tcp_established_timeout = %q
  log_prefix              = "tfacc"
}
`, zone, policy, tcp, timeout))
	}
	resource.Test(t, accLifecycle(t,
		cfg("2h", `["22"]`),
		cfg("4h", `["22", "8443"]`),
		[]string{"testudo_firewall_policy.p"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_firewall_policy.p", "scope", "global"),
			resource.TestCheckTypeSetElemAttrPair("testudo_firewall_policy.p", "management_zones.*", "testudo_zone.mgmt", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_firewall_policy.p", "tcp_established_timeout", "4h"),
			resource.TestCheckResourceAttr("testudo_firewall_policy.p", "allow_tcp_ports.1", "8443"),
		),
	))
}

// TestAccRuleWithServicesAndHosts ties group 1 to the first slice: a
// filter rule whose services and to_addresses name a service group and a
// host group.
func TestAccRuleWithServicesAndHosts(t *testing.T) {
	p := accName("x")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{{
			Config: accConfig(fmt.Sprintf(`
resource "testudo_host" "db" {
  name      = "%[1]s-db"
  addresses = ["192.0.2.50"]
}

resource "testudo_host_group" "dbs" {
  name    = "%[1]s-dbs"
  members = [testudo_host.db.id]
}

resource "testudo_service" "pg" {
  name     = "%[1]s-pg"
  protocol = "tcp"
  ports    = ["5432"]
}

resource "testudo_service_group" "db" {
  name    = "%[1]s-db-svcs"
  members = [testudo_service.pg.id]
}

resource "testudo_filter_rule" "to_db" {
  name         = "%[1]s-to-db"
  action       = "accept"
  protocol     = "tcp"
  to_addresses = [{ ref = testudo_host_group.dbs.id }]
  services     = [{ ref = testudo_service_group.db.id }, { literal = "6432" }]
}
`, p)),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair("testudo_filter_rule.to_db", "to_addresses.0.ref", "testudo_host_group.dbs", "id"),
				resource.TestCheckResourceAttrPair("testudo_filter_rule.to_db", "services.0.ref", "testudo_service_group.db", "id"),
				resource.TestCheckResourceAttr("testudo_filter_rule.to_db", "services.1.literal", "6432"),
				accCheckNothingPending(t),
			),
		}},
	})
}
