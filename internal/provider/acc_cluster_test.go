// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6f of #9: cluster and settings. Sites,
// cluster nodes, HA pairs, fabrics and the default-data ledger are data
// sources only. The settings act on the nodes they apply to, so the tests
// give them to the node made for the test (accForeignNode); on a real
// cluster those tests skip.

// TestAccClusterLists reads the cluster's lists. It creates nothing, so
// it also runs against a real cluster.
func TestAccClusterLists(t *testing.T) {
	accMayView(t, "site", "cluster_node", "ha_pair", "fabric")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: accConfig(`
data "testudo_sites" "all" {}
data "testudo_cluster_nodes" "all" {}
data "testudo_ha_pairs" "all" {}
data "testudo_fabrics" "all" {}
`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("data.testudo_sites.all", "items.#"),
				resource.TestCheckResourceAttrSet("data.testudo_cluster_nodes.all", "items.#"),
				resource.TestCheckResourceAttrSet("data.testudo_ha_pairs.all", "items.#"),
				resource.TestCheckResourceAttrSet("data.testudo_fabrics.all", "items.#"),
			),
		}},
	})
}

// TestAccClusterNodeLookup looks up the node made for the test, and its
// site through the node's reference.
func TestAccClusterNodeLookup(t *testing.T) {
	accNeeds(t, "site", "cluster_node")
	node, site := accForeignNodeAndSite(t)
	nodeID, siteID := strings.TrimPrefix(node, "node:"), strings.TrimPrefix(site, "site:")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: accConfig(fmt.Sprintf(`
data "testudo_cluster_node" "n" {
  id = %q
}

data "testudo_site" "s" {
  id = data.testudo_cluster_node.n.site
}
`, nodeID)),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.testudo_cluster_node.n", "address", "192.0.2.250"),
				resource.TestCheckResourceAttr("data.testudo_cluster_node.n", "site", siteID),
				resource.TestCheckResourceAttr("data.testudo_site.s", "id", siteID),
				resource.TestCheckResourceAttr("data.testudo_site.s", "location", "terraform acceptance test"),
			),
		}},
	})
}

// TestAccNodeSettings: DNS, time and the sign-in notice of the node made
// for the test.
func TestAccNodeSettings(t *testing.T) {
	accNeeds(t, "node_settings")
	node := accForeignNode(t)
	name := accName("settings")
	cfg := func(zone, notice string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_node_settings" "n" {
  name           = %q
  scope          = %q
  dns_mode       = "custom"
  dns_servers    = ["192.0.2.53"]
  search_domains = ["lab.example.org"]
  ntp_mode       = "custom"
  ntp_servers    = ["192.0.2.123"]
  time_zone      = %q
  login_notice   = %q
}
`, name, node, zone, notice))
	}
	resource.Test(t, accLifecycle(t,
		cfg("Europe/Berlin", "Authorised use only."),
		cfg("UTC", "Authorised use only. Logged."),
		[]string{"testudo_node_settings.n"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_node_settings.n", "dns_servers.0", "192.0.2.53"),
			resource.TestCheckNoResourceAttr("testudo_node_settings.n", "sentry_dsn"),
			accCheckNoSecretsInState(),
		),
		resource.TestCheckResourceAttr("testudo_node_settings.n", "time_zone", "UTC"),
	))
}

// TestAccClusterSettings: network access settings for the test's site, a
// rollout policy whose canary is the test's node, the access settings'
// virtual address pools, and an AI endpoint (disabled).
func TestAccClusterSettings(t *testing.T) {
	accNeeds(t, "credential", "nac_settings", "rollout_policy", "access_settings", "ai_endpoint")
	node, site := accForeignNodeAndSite(t)
	nac, rollout, access, ai, cred := accName("nac"), accName("rollout"), accName("access"), accName("ai"), accName("aikey")
	cfg := func(mode string, maxFailed int, pool string, timeout int) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_nac_settings" "site" {
  name           = %[1]q
  scope          = %[6]q
  default_mode   = %[8]q
  mab            = true
  eap_tls        = true
  fail_mode      = "reject"
  reauthenticate = "8h"
}

resource "testudo_rollout_policy" "canary" {
  name        = %[2]q
  canary_node = %[7]q
  max_failed  = %[9]d
}

resource "testudo_access_settings" "pools" {
  name            = %[3]q
  virtual_pool_v4 = %[10]q
  virtual_pool_v6 = "fd00:5e:10::/64"
}

resource "testudo_credential" "ai" {
  name             = %[5]q
  type             = "bearer"
  value_wo         = "tfacc-ai-api-key"
  value_wo_version = 1
}

resource "testudo_ai_endpoint" "local" {
  name        = %[4]q
  url         = "https://ai.example.org/v1"
  model       = "testudo-small"
  location    = "local"
  model_class = "small"
  credential  = testudo_credential.ai.id
  timeout_sec = %[11]d
}
`, nac, rollout, access, ai, cred, site, strings.TrimPrefix(node, "node:"), mode, maxFailed, pool, timeout))
	}
	resource.Test(t, accLifecycle(t,
		cfg("monitor", 1, "100.64.10.0/24", 30),
		cfg("enforce", 2, "100.64.10.0/23", 60),
		[]string{"testudo_nac_settings.site", "testudo_rollout_policy.canary", "testudo_access_settings.pools", "testudo_ai_endpoint.local"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_nac_settings.site", "default_mode", "monitor"),
			resource.TestCheckResourceAttrPair("testudo_ai_endpoint.local", "credential", "testudo_credential.ai", "id"),
			accCheckNoSecretsInState("tfacc-ai-api-key"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_rollout_policy.canary", "max_failed", "2"),
			resource.TestCheckResourceAttr("testudo_access_settings.pools", "virtual_pool_v4", "100.64.10.0/23"),
			resource.TestCheckResourceAttr("testudo_ai_endpoint.local", "timeout_sec", "60"),
		),
	))
}

// TestAccUpdatePolicy: where nodes find signed releases and when they take
// them (dateo/testudo ADR 0047); a global policy with a weekend window.
func TestAccUpdatePolicy(t *testing.T) {
	accNeeds(t, "update_policy")
	name := accName("updates")
	cfg := func(channel, to string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_update_policy" "p" {
  name           = %[1]q
  channel        = %[2]q
  source         = "https://releases.example.org/testudo"
  check_interval = "12h"
  window_days    = ["sat", "sun"]
  window_from    = "02:00"
  window_to      = %[3]q
  window_tz      = "Europe/Berlin"
  reboot         = "in_window"
}
`, name, channel, to))
	}
	resource.Test(t, accLifecycle(t,
		cfg("stable", "05:00"),
		cfg("1.4.2", "04:00"),
		[]string{"testudo_update_policy.p"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_update_policy.p", "channel", "stable"),
			resource.TestCheckResourceAttr("testudo_update_policy.p", "window_days.#", "2"),
			resource.TestCheckResourceAttr("testudo_update_policy.p", "window_tz", "Europe/Berlin"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_update_policy.p", "channel", "1.4.2"),
			resource.TestCheckResourceAttr("testudo_update_policy.p", "window_to", "04:00"),
		),
	))
}
