// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Acceptance tests for group 2 of #9: network (interface, vlan, bond,
// bridge, vrf, gateway, route, policy_route).
//
// Every object here is scoped to a node that is not the test target
// (accForeignNode): a site and a cluster node made for the test. Testudo
// stores and validates the objects through the real API, which is what the
// provider is responsible for, but applies none of them: a stage only
// applies what is scoped to its own node (model.AppliesTo). Nothing reaches
// the test container's links, and no VRF device makes the host load its vrf
// module. Applying network configuration is covered by Testudo's own
// namespace tests.

// accForeignNode makes a site and a cluster node for one test, through the
// API, and returns the node's scope ("node:<id>"). Testudo refuses a scope
// that names a node it does not know, so the node has to exist; it is
// nobody's: its name matches no cluster member, and its address is from
// TEST-NET. Both are deleted after the test.
//
// It skips the test on a target that has cluster nodes of its own (a real
// cluster such as a lab pair): a node added there could take part in its
// fabric. scripts/testenv.sh starts a standalone target.
func accForeignNode(t *testing.T) string {
	t.Helper()
	node, _ := accForeignNodeAndSite(t)
	return node
}

// accForeignNodeAndSite is accForeignNode that also returns the site's
// scope ("site:<id>").
func accForeignNodeAndSite(t *testing.T) (node, site string) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests run with %s=1", resource.EnvTfAcc)
	}
	testAccPreCheck(t)
	ctx, cancel := accCtx()
	defer cancel()
	nodes, err := accClient(t).Objects("cluster-nodes").List(ctx, "")
	if err != nil {
		t.Fatalf("listing cluster nodes: %v", err)
	}
	if len(nodes) > 0 {
		t.Skipf("the target has %d cluster node(s): this test adds a node of its own and needs a standalone target (scripts/testenv.sh)", len(nodes))
	}
	name := accName("node")
	siteID := accCreate(t, "sites", client.Object{"name": accName("site"), "scope": "global", "location": "terraform acceptance test"})
	nodeID := accCreate(t, "cluster-nodes", client.Object{
		"name": name, "hostname": name + ".invalid", "address": "192.0.2.250", "site": siteID, "scope": "global",
	})
	t.Cleanup(func() {
		accDelete(t, "cluster-nodes", nodeID)
		accDelete(t, "sites", siteID)
	})
	return "node:" + nodeID, "site:" + siteID
}

// accDevice is a short device name: kernel names have at most 15
// characters, and so do VRF names, which become devices.
func accDevice(prefix string) string {
	return prefix + acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
}

func TestAccInterface(t *testing.T) {
	node, dev, zone := accForeignNode(t), accDevice("tf"), accName("zone")
	cfg := func(mtu int, addresses string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "z" {
  name           = %q
  default_action = "drop"
}

resource "testudo_interface" "i" {
  name      = %[2]q
  device    = %[2]q
  scope     = %[3]q
  zone      = testudo_zone.z.id
  addresses = %[4]s
  mtu       = %[5]d
  enabled   = true
}
`, zone, dev, node, addresses, mtu))
	}
	resource.Test(t, accLifecycle(t,
		cfg(1500, `["198.51.100.1/24"]`),
		cfg(1400, `["198.51.100.1/24", "2001:db8:100::1/64"]`),
		[]string{"testudo_interface.i"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_interface.i", "scope", node),
			resource.TestCheckResourceAttrPair("testudo_interface.i", "zone", "testudo_zone.z", "id"),
			resource.TestCheckResourceAttr("testudo_interface.i", "mtu", "1500"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_interface.i", "mtu", "1400"),
			resource.TestCheckResourceAttr("testudo_interface.i", "addresses.1", "2001:db8:100::1/64"),
		),
	))
}

// TestAccLinks covers the links Testudo builds from interfaces: a bond of
// two, a bridge over one, and a VLAN on one.
func TestAccLinks(t *testing.T) {
	node := accForeignNode(t)
	m0, m1, port, parent := accDevice("tm"), accDevice("tm"), accDevice("tp"), accDevice("tv")
	bond, br, vlan := accDevice("bo"), accDevice("br"), accDevice("vl")
	cfg := func(vid int, miimon int) string {
		return accConfig(fmt.Sprintf(`
locals {
  node = %[1]q
}

resource "testudo_interface" "m0" {
  name    = %[2]q
  device  = %[2]q
  scope   = local.node
  enabled = true
}

resource "testudo_interface" "m1" {
  name    = %[3]q
  device  = %[3]q
  scope   = local.node
  enabled = true
}

resource "testudo_interface" "port" {
  name    = %[4]q
  device  = %[4]q
  scope   = local.node
  enabled = true
}

resource "testudo_interface" "parent" {
  name    = %[5]q
  device  = %[5]q
  scope   = local.node
  enabled = true
}

resource "testudo_bond" "b" {
  name    = %[6]q
  device  = %[6]q
  scope   = local.node
  mode    = "active-backup"
  members = [testudo_interface.m0.id, testudo_interface.m1.id]
  primary = testudo_interface.m0.id
  miimon  = %[10]d
  enabled = true
}

resource "testudo_bridge" "br" {
  name    = %[7]q
  device  = %[7]q
  scope   = local.node
  ports   = [testudo_interface.port.id]
  stp     = true
  enabled = true
}

resource "testudo_vlan" "v" {
  name     = %[8]q
  device   = %[8]q
  scope    = local.node
  parent   = testudo_interface.parent.id
  vid      = %[9]d
  protocol = "802.1q"
  enabled  = true
}
`, node, m0, m1, port, parent, bond, br, vlan, vid, miimon))
	}
	resource.Test(t, accLifecycle(t,
		cfg(100, 100),
		cfg(200, 200),
		[]string{"testudo_bond.b", "testudo_vlan.v"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_bond.b", "members.#", "2"),
			resource.TestCheckResourceAttrPair("testudo_bond.b", "primary", "testudo_interface.m0", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_bridge.br", "ports.*", "testudo_interface.port", "id"),
			resource.TestCheckResourceAttrPair("testudo_vlan.v", "parent", "testudo_interface.parent", "id"),
			resource.TestCheckResourceAttr("testudo_vlan.v", "vid", "100"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_vlan.v", "vid", "200"),
			resource.TestCheckResourceAttr("testudo_bond.b", "miimon", "200"),
		),
	))
}

// TestAccRouting covers a VRF with an interface in it, a gateway on that
// interface, a route through the gateway, one through a gateway group, and
// a policy route. The group is named through the gateway's attribute:
// Testudo refuses a group no gateway belongs to yet, and the reference
// makes Terraform create the gateway first.
func TestAccRouting(t *testing.T) {
	node := accForeignNode(t)
	vrf, dev, gw, r1, r2, pr := accDevice("vr"), accDevice("tr"), accName("gw"), accName("r1"), accName("r2"), accName("pr")
	cfg := func(metric int) string {
		return accConfig(fmt.Sprintf(`
locals {
  node = %[1]q
}

resource "testudo_vrf" "v" {
  name     = %[2]q
  scope    = local.node
  table    = 100
  networks = ["10.50.0.0/16"]
}

resource "testudo_interface" "up" {
  name      = %[3]q
  device    = %[3]q
  scope     = local.node
  vrf       = testudo_vrf.v.id
  addresses = ["198.51.100.2/24"]
  enabled   = true
}

resource "testudo_gateway" "g" {
  name      = %[4]q
  scope     = local.node
  address   = "198.51.100.254"
  interface = testudo_interface.up.id
  vrf       = testudo_vrf.v.id
  group     = "uplinks"
  priority  = 10
  weight    = 5
  monitor   = "198.51.100.254"
  enabled   = true
}

resource "testudo_route" "via_gateway" {
  name        = %[5]q
  scope       = local.node
  destination = "10.60.0.0/16"
  gateway     = testudo_gateway.g.id
  vrf         = testudo_vrf.v.id
  metric      = %[8]d
  enabled     = true
}

resource "testudo_route" "via_group" {
  name          = %[6]q
  scope         = local.node
  destination   = "10.70.0.0/16"
  gateway_group = testudo_gateway.g.group
  enabled       = true
}

resource "testudo_policy_route" "p" {
  name          = %[7]q
  scope         = local.node
  mark          = 42
  table         = 200
  gateway_group = testudo_gateway.g.group
  enabled       = true
}
`, node, vrf, dev, gw, r1, r2, pr, metric))
	}
	resource.Test(t, accLifecycle(t,
		cfg(100),
		cfg(200),
		[]string{"testudo_route.via_gateway"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_interface.up", "vrf", "testudo_vrf.v", "id"),
			resource.TestCheckResourceAttrPair("testudo_gateway.g", "interface", "testudo_interface.up", "id"),
			resource.TestCheckResourceAttrPair("testudo_route.via_gateway", "gateway", "testudo_gateway.g", "id"),
			resource.TestCheckResourceAttr("testudo_route.via_group", "gateway_group", "uplinks"),
			resource.TestCheckResourceAttr("testudo_policy_route.p", "mark", "42"),
		),
		resource.TestCheckResourceAttr("testudo_route.via_gateway", "metric", "200"),
	))
}

// TestAccRouteNeedsGateway checks the generated config validators from
// x-required-without and x-excluded-with: Terraform refuses the plan, so
// nothing reaches Testudo.
func TestAccRouteNeedsGateway(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accConfig(`
resource "testudo_route" "r" {
  name        = "no-gateway"
  destination = "10.80.0.0/16"
}
`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid\s+attribute\s+combination.*Set\s+gateway\s+or\s+gateway_group`),
			},
			{
				Config: accConfig(`
resource "testudo_route" "r" {
  name          = "both"
  destination   = "10.80.0.0/16"
  gateway       = "00000000-0000-4000-8000-000000000001"
  gateway_group = "uplinks"
}
`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid\s+attribute\s+combination.*gateway_group\s+cannot\s+be\s+set\s+together\s+with\s+gateway`),
			},
		},
	})
}
