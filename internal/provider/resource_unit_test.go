// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These tests run real Terraform against fakeAPI. They check the generic
// resource and data source code that every generated kind shares: create,
// read, update, import, delete, drift, and that no apply leaves a diff
// behind (the framework plans again after every step).

func fakeProviderBlock(url string) string {
	return fmt.Sprintf(`
provider "testudo" {
  endpoint = %q
  token    = "test"
  insecure = true
}
`, url)
}

func TestUnitZoneAndRuleLifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if n := api.count("zones") + api.count("filter-rules"); n != 0 {
				return fmt.Errorf("%d objects left after destroy", n)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				// Create: a zone and a rule that references it. Optional
				// attributes left out must not show a diff afterwards.
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "drop"
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
  enabled   = true
  labels    = { team = "net" }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("testudo_zone.lan", "id", regexp.MustCompile(`^[0-9a-f-]{36}$`)),
					resource.TestCheckResourceAttr("testudo_zone.lan", "scope", "global"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "version", "1"),
					resource.TestCheckNoResourceAttr("testudo_zone.lan", "intra_zone"),
					resource.TestCheckResourceAttrPair("testudo_filter_rule.allow", "from_zones.0", "testudo_zone.lan", "id"),
					resource.TestCheckResourceAttr("testudo_filter_rule.allow", "labels.team", "net"),
					func(*terraform.State) error {
						if api.pending != 0 {
							return fmt.Errorf("change %d left pending", api.pending)
						}
						return nil
					},
				),
			},
			{
				// Update in place, including setting a bool to false and
				// removing an optional attribute.
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "reject"
  description    = "inside"
  intra_zone     = false
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.lan", "default_action", "reject"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "intra_zone", "false"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "version", "2"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.allow", "labels.%"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.allow", "enabled"),
				),
			},
			{
				// Import by id gives the same state.
				ResourceName:            "testudo_zone.lan",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "intra_zone"},
			},
			{
				// Drift: someone changes the zone in the console. Terraform
				// sees it and puts it back.
				PreConfig: func() {
					api.edit("zones", "lan", func(o map[string]any) { o["default_action"] = "accept" })
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "reject"
  description    = "inside"
  intra_zone     = false
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
}

data "testudo_zone" "by_name" {
  name       = "lan"
  depends_on = [testudo_zone.lan]
}

data "testudo_filter_rules" "all" {
  depends_on = [testudo_filter_rule.allow]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.lan", "default_action", "reject"),
					resource.TestCheckResourceAttrPair("data.testudo_zone.by_name", "id", "testudo_zone.lan", "id"),
					resource.TestCheckResourceAttr("data.testudo_zone.by_name", "anti_spoof", "false"),
					resource.TestCheckResourceAttr("data.testudo_filter_rules.all", "items.#", "1"),
					resource.TestCheckResourceAttr("data.testudo_filter_rules.all", "items.0.name", "allow-lan"),
				),
			},
		},
	})
}

func TestUnitDeleteRemovedOutsideTerraform(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)
	cfg := p + `
resource "testudo_alias" "a" {
  name = "a"
  type = "host"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				// A 404 on read removes the resource from state; the plan
				// creates it again.
				PreConfig: func() {
					api.mu.Lock()
					for id := range api.objects["aliases"] {
						delete(api.objects["aliases"], id)
					}
					api.mu.Unlock()
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestUnitConflictAndInUse(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)
	base := p + `
resource "testudo_zone" "dmz" {
  name           = "dmz"
  default_action = "drop"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: base},
			{
				// A rule that references the zone.
				Config: base + `
resource "testudo_filter_rule" "r" {
  name       = "r"
  action     = "drop"
  protocol   = "any"
  to_zones   = [testudo_zone.dmz.id]
}
`,
			},
			{
				// Remove the zone from the configuration while the rule
				// still points at it (through a data source, so Terraform
				// cannot order the delete after the rule): in_use lists the
				// rule.
				Config: p + `
resource "testudo_filter_rule" "r" {
  name       = "r"
  action     = "drop"
  protocol   = "any"
  to_zones   = ["` + "${data.testudo_zone.dmz.id}" + `"]
}

data "testudo_zone" "dmz" {
  name = "dmz"
}
`,
				ExpectError: regexp.MustCompile(`(?s)still\s+in\s+use.*filter_rule\s+"r".*to_zones`),
			},
			{
				// Clean up: drop the reference so the zone can go.
				PreConfig: func() {
					api.edit("filter-rules", "r", func(o map[string]any) { delete(o, "to_zones") })
				},
				Config: p,
			},
		},
	})
}

func TestUnitInvalidFieldPointsAtAttribute(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderBlock(srv.URL) + `
resource "testudo_zone" "z" {
  name           = "invalid"
  default_action = "drop"
}
`,
			ExpectError: regexp.MustCompile(`(?s)with testudo_zone\.z,.*name.*is\s+not\s+allowed`),
		}},
	})
}

func TestUnitInvalidListElementPointsAtAttribute(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderBlock(srv.URL) + `
resource "testudo_alias" "bad" {
  name    = "bad"
  type    = "fqdn"
  entries = ["printer.example.org", "notaname"]
}
`,
			ExpectError: regexp.MustCompile(`(?s)invalid\s+value.*with\s+testudo_alias\.bad,.*notaname\s+is\s+not\s+valid:\s+expected\s+a\s+DNS\s+name`),
		}},
	})
}

// TestUnitMatchFields covers the Match lists: Testudo takes references and
// typed-in values and answers with objects ({"ref": ...}).
func TestUnitMatchFields(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fakeProviderBlock(srv.URL) + `
resource "testudo_alias" "a" {
  name    = "a"
  type    = "identity"
  entries = ["alice"]
}

resource "testudo_filter_rule" "r" {
  name           = "r"
  action         = "accept"
  protocol       = "tcp"
  from_addresses = [{ ref = testudo_alias.a.id }]
  to_addresses   = [{ literal = "192.0.2.0/24" }, { literal = "192.0.2.7", negate = true }]
  services       = [{ literal = "8000-8100" }]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("testudo_filter_rule.r", "from_addresses.0.ref", "testudo_alias.a", "id"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.r", "from_addresses.0.literal"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "to_addresses.1.negate", "true"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "services.0.literal", "8000-8100"),
				),
			},
			{
				ResourceName:            "testudo_filter_rule.r",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}
