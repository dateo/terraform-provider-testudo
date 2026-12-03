// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Acceptance tests for testudo_zone, testudo_alias and testudo_filter_rule
// against a real Testudo (scripts/testenv.sh). TF_ACC=1 runs them.

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestAccZone(t *testing.T) {
	name := accName("zone")
	cfg := func(action, desc string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "z" {
  name           = %q
  default_action = %q
  description    = %q
  intra_zone     = true
  anti_spoof     = true
  labels         = { owner = "terraform" }
}
`, name, action, desc))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg("drop", "created by terraform"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("testudo_zone.z", "id", uuidRE),
					resource.TestCheckResourceAttr("testudo_zone.z", "name", name),
					resource.TestCheckResourceAttr("testudo_zone.z", "scope", "global"),
					resource.TestCheckResourceAttr("testudo_zone.z", "intra_zone", "true"),
					resource.TestCheckResourceAttr("testudo_zone.z", "labels.owner", "terraform"),
					resource.TestCheckResourceAttrSet("testudo_zone.z", "created_at"),
					accCheckNothingPending(t),
				),
			},
			{
				ResourceName:            "testudo_zone.z",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				Config: cfg("reject", "changed by terraform"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("testudo_zone.z", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.z", "default_action", "reject"),
					resource.TestCheckResourceAttr("testudo_zone.z", "description", "changed by terraform"),
					accCheckNothingPending(t),
				),
			},
		},
	})
}

func TestAccAlias(t *testing.T) {
	name := accName("alias")
	cfg := func(entries string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_alias" "a" {
  name        = %q
  type        = "identity"
  entries     = %s
  description = "users the rules match"
}
`, name, entries))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg(`["alice", "group:admins"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("testudo_alias.a", "id", uuidRE),
					resource.TestCheckResourceAttr("testudo_alias.a", "type", "identity"),
					resource.TestCheckResourceAttr("testudo_alias.a", "entries.#", "2"),
					resource.TestCheckResourceAttr("testudo_alias.a", "entries.1", "group:admins"),
				),
			},
			{
				ResourceName:            "testudo_alias.a",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				Config: cfg(`["alice", "bob", "group:admins"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("testudo_alias.a", plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr("testudo_alias.a", "entries.#", "3"),
			},
		},
	})
}

// TestAccFilterRuleReferences covers testudo_filter_rule and the references
// between the three kinds: a rule from one zone and an alias to another
// zone. Destroy has to remove the rule before what it references.
func TestAccFilterRuleReferences(t *testing.T) {
	lan, dmz, users, rule := accName("lan"), accName("dmz"), accName("users"), accName("rule")
	cfg := func(action string, log bool) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "lan" {
  name           = %q
  default_action = "drop"
}

resource "testudo_zone" "dmz" {
  name           = %q
  default_action = "drop"
}

resource "testudo_alias" "users" {
  name    = %q
  type    = "identity"
  entries = ["alice"]
}

resource "testudo_filter_rule" "r" {
  name           = %q
  action         = %q
  protocol       = "tcp"
  from_zones     = [testudo_zone.lan.id]
  from_addresses = [{ ref = testudo_alias.users.id }]
  to_zones       = [testudo_zone.dmz.id]
  to_addresses   = [{ literal = "192.0.2.0/24" }, { literal = "192.0.2.7", negate = true }]
  states         = ["new"]
  log            = %t
  ticket         = "CHG-1"
}
`, lan, dmz, users, rule, action, log))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg("accept", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("testudo_filter_rule.r", "from_zones.0", "testudo_zone.lan", "id"),
					resource.TestCheckResourceAttrPair("testudo_filter_rule.r", "to_zones.0", "testudo_zone.dmz", "id"),
					resource.TestCheckResourceAttrPair("testudo_filter_rule.r", "from_addresses.0.ref", "testudo_alias.users", "id"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "to_addresses.0.literal", "192.0.2.0/24"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "to_addresses.1.negate", "true"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "log", "true"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "states.0", "new"),
					accCheckNothingPending(t),
				),
			},
			{
				ResourceName:            "testudo_filter_rule.r",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				Config: cfg("drop", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("testudo_filter_rule.r", plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr("testudo_filter_rule.r", "action", "drop"),
			},
		},
	})
}

// TestAccDrift changes an object through the API between two steps: the
// plan shows the change, and the update succeeds with the new version in
// If-Match (refresh reads it into private state).
func TestAccDrift(t *testing.T) {
	name := accName("drift")
	var id string
	cfg := accConfig(fmt.Sprintf(`
resource "testudo_zone" "z" {
  name           = %q
  default_action = "drop"
  description    = "as configured"
}
`, name))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check:  accCaptureID("testudo_zone.z", &id),
			},
			{
				PreConfig: func() {
					accEdit(t, "zones", id, func(o client.Object) {
						o["description"] = "changed in the console"
						o["default_action"] = "accept"
					})
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("testudo_zone.z", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.z", "description", "as configured"),
					resource.TestCheckResourceAttr("testudo_zone.z", "default_action", "drop"),
					// The update carried the version read after the console's
					// change; a stale If-Match would have failed with 409.
					accCheckNothingPending(t),
				),
			},
		},
	})
}

// TestAccDeleteReferenced deletes a zone that a rule made outside
// Terraform still references: the error names the rule from used_by.
func TestAccDeleteReferenced(t *testing.T) {
	zone, rule := accName("zone"), accName("outside")
	var zoneID, ruleID string
	cfg := accConfig(fmt.Sprintf(`
resource "testudo_zone" "z" {
  name           = %q
  default_action = "drop"
}
`, zone))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check:  accCaptureID("testudo_zone.z", &zoneID),
			},
			{
				PreConfig: func() {
					ruleID = accCreate(t, "filter-rules", client.Object{
						"name": rule, "action": "drop", "protocol": "any", "scope": "global", "to_zones": []any{zoneID},
					})
				},
				// The zone leaves the configuration; Testudo refuses to
				// delete it while the rule points at it.
				Config:      accConfig(),
				ExpectError: regexp.MustCompile(`(?s)still\s+in\s+use.*filter_rule\s+"` + regexp.QuoteMeta(rule) + `".*to_zones`),
			},
			{
				// Without the rule the delete goes through.
				PreConfig: func() { accDelete(t, "filter-rules", ruleID) },
				Config:    accConfig(),
			},
		},
	})
}

// TestAccParallelRules creates 20 rules in one apply at Terraform's default
// parallelism of 10. The provider serializes the writes; nothing may be
// left pending.
func TestAccParallelRules(t *testing.T) {
	prefix := accName("par")
	cfg := accConfig(fmt.Sprintf(`
resource "testudo_zone" "z" {
  name           = "%[1]s-zone"
  default_action = "drop"
}

resource "testudo_filter_rule" "r" {
  count    = 20
  name     = "%[1]s-${count.index}"
  action   = "accept"
  protocol = "udp"
  to_zones = [testudo_zone.z.id]
  sequence = 1000 + count.index
}
`, prefix))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{{
			Config: cfg,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("testudo_filter_rule.r.19", "sequence", "1019"),
				resource.TestCheckResourceAttrPair("testudo_filter_rule.r.0", "to_zones.0", "testudo_zone.z", "id"),
				accCheckNothingPending(t),
			),
		}},
	})
}

// TestAccValidationError shows the field-level message of a 422 at the
// attribute: an fqdn alias whose entry is not a DNS name. The provider's
// own validators accept it; only Testudo knows the rule.
func TestAccValidationError(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{{
			Config: accConfig(fmt.Sprintf(`
resource "testudo_alias" "bad" {
  name    = %q
  type    = "fqdn"
  entries = ["printer.example.org", "notaname"]
}
`, accName("bad"))),
			ExpectError: regexp.MustCompile(`(?s)invalid\s+value.*with\s+testudo_alias\.bad,.*notaname\s+is\s+not\s+valid:\s+expected\s+a\s+DNS\s+name`),
		}},
	})
}
