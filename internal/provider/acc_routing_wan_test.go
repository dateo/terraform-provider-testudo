// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6a of #9: routing and WAN (bgp_neighbor,
// ospf_area, path_policy, dhcp_relay, dhcpv6_client, pppoe, dynamic_dns,
// xdp_filter, app_rule). Their stages drive FRR, pppd, the DHCP relay, XDP
// and Suricata, which the test image does not have, so as in the network
// tests every object is scoped to a node made for the test
// (accForeignNode): stored and checked, never applied. On a real cluster
// these tests skip.

// TestAccRoutingProtocols: a BGP neighbor, an OSPF area over an interface,
// and a path policy.
func TestAccRoutingProtocols(t *testing.T) {
	node, dev := accForeignNode(t), accDevice("rp")
	bgp, ospf, path := accName("bgp"), accName("ospf"), accName("path")
	cfg := func(remoteAS int, stub bool) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_interface" "core" {
  name      = %[1]q
  device    = %[1]q
  scope     = %[2]q
  addresses = ["198.51.100.1/24"]
  enabled   = true
}

resource "testudo_bgp_neighbor" "isp" {
  name          = %[3]q
  scope         = %[2]q
  address       = "198.51.100.254"
  local_as      = 64512
  remote_as     = %[6]d
  announce      = ["203.0.113.0/24"]
  update_source = testudo_interface.core.id
  bfd           = true
  enabled       = true
}

resource "testudo_ospf_area" "backbone" {
  name       = %[4]q
  scope      = %[2]q
  area       = "0.0.0.1"
  interfaces = [testudo_interface.core.id]
  stub       = %[7]t
  enabled    = true
}

resource "testudo_path_policy" "voice" {
  name    = %[5]q
  scope   = %[2]q
  mark    = 7
  prefer  = "lowest_latency"
  enabled = true
}
`, dev, node, bgp, ospf, path, remoteAS, stub))
	}
	resource.Test(t, accLifecycle(t,
		cfg(64500, true),
		cfg(64501, false),
		[]string{"testudo_bgp_neighbor.isp"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_bgp_neighbor.isp", "update_source", "testudo_interface.core", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_ospf_area.backbone", "interfaces.*", "testudo_interface.core", "id"),
			resource.TestCheckResourceAttr("testudo_path_policy.voice", "prefer", "lowest_latency"),
			accCheckNoSecretsInState(),
		),
		resource.TestCheckResourceAttr("testudo_bgp_neighbor.isp", "remote_as", "64501"),
	))
}

// TestAccWAN: PPPoE over an interface, a DHCPv6 client, a DHCP relay, and
// dynamic DNS with its TSIG secret in a credential.
func TestAccWAN(t *testing.T) {
	accNeeds(t, "credential")
	node, wan, lan := accForeignNode(t), accDevice("wn"), accDevice("ln")
	pppoe, v6, relay, ddns, cred := accName("ppp"), accName("v6"), accName("relay"), accName("ddns"), accName("tsig")
	cfg := func(mtu int, ttl int) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_interface" "wan" {
  name    = %[1]q
  device  = %[1]q
  scope   = %[3]q
  enabled = true
}

resource "testudo_interface" "lan" {
  name      = %[2]q
  device    = %[2]q
  scope     = %[3]q
  addresses = ["198.51.100.1/24"]
  enabled   = true
}

resource "testudo_pppoe" "isp" {
  name          = %[4]q
  scope         = %[3]q
  device        = "ppp0"
  parent        = testudo_interface.wan.id
  username      = "customer@isp.example"
  mtu           = %[9]d
  default_route = true
  enabled       = true
}

resource "testudo_dhcpv6_client" "wan" {
  name          = %[5]q
  scope         = %[3]q
  interface     = testudo_interface.wan.id
  prefix_length = 56
  enabled       = true
}

resource "testudo_dhcp_relay" "lan" {
  name       = %[6]q
  scope      = %[3]q
  interfaces = [testudo_interface.lan.id]
  servers    = ["198.51.100.67"]
  enabled    = true
}

resource "testudo_credential" "tsig" {
  name             = %[8]q
  type             = "basic"
  username         = "gw-key"
  value_wo         = "c2VjcmV0LXRzaWcta2V5LWZvci10ZXN0cw=="
  value_wo_version = 1
}

resource "testudo_dynamic_dns" "home" {
  name           = %[7]q
  scope          = %[3]q
  dns_provider   = "rfc2136"
  server         = "198.51.100.53"
  zone           = "home.example.org"
  hostnames      = ["gw.home.example.org"]
  tsig_algorithm = "hmac-sha256"
  credential     = testudo_credential.tsig.id
  address_from   = "interface"
  interface      = testudo_interface.wan.id
  ttl            = %[10]d
  enabled        = true
}
`, wan, lan, node, pppoe, v6, relay, ddns, cred, mtu, ttl))
	}
	resource.Test(t, accLifecycle(t,
		cfg(1492, 60),
		cfg(1480, 120),
		[]string{"testudo_pppoe.isp", "testudo_dynamic_dns.home"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_pppoe.isp", "parent", "testudo_interface.wan", "id"),
			resource.TestCheckResourceAttr("testudo_dynamic_dns.home", "dns_provider", "rfc2136"),
			resource.TestCheckResourceAttrPair("testudo_dynamic_dns.home", "credential", "testudo_credential.tsig", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_dhcp_relay.lan", "interfaces.*", "testudo_interface.lan", "id"),
			accCheckNoSecretsInState("c2VjcmV0LXRzaWcta2V5LWZvci10ZXN0cw=="),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_pppoe.isp", "mtu", "1480"),
			resource.TestCheckResourceAttr("testudo_dynamic_dns.home", "ttl", "120"),
		),
	))
}

// TestAccEdgeFilters: an XDP filter on an interface and an application
// rule whose source is a host (a Match list, like a filter rule's).
func TestAccEdgeFilters(t *testing.T) {
	node, dev, host, xdp, app := accForeignNode(t), accDevice("xd"), accName("guest"), accName("xdp"), accName("app")
	cfg := func(rate int, action string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_interface" "edge" {
  name    = %[1]q
  device  = %[1]q
  scope   = %[2]q
  enabled = true
}

resource "testudo_host" "guest" {
  name      = %[3]q
  addresses = ["198.51.100.77"]
}

resource "testudo_xdp_filter" "edge" {
  name       = %[4]q
  scope      = %[2]q
  interfaces = [testudo_interface.edge.id]
  mode       = "generic"
  syn_rate   = %[6]d
  tcp_ports  = ["22", "443"]
  enabled    = true
}

resource "testudo_app_rule" "no_ssh" {
  name             = %[5]q
  scope            = %[2]q
  action           = %[7]q
  applications     = ["ssh"]
  source           = [{ ref = testudo_host.guest.id }]
  destination_nets = ["203.0.113.0/24"]
  enabled          = true
}
`, dev, node, host, xdp, app, rate, action))
	}
	resource.Test(t, accLifecycle(t,
		cfg(1000, "drop"),
		cfg(2000, "accept"),
		[]string{"testudo_xdp_filter.edge", "testudo_app_rule.no_ssh"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckTypeSetElemAttrPair("testudo_xdp_filter.edge", "interfaces.*", "testudo_interface.edge", "id"),
			resource.TestCheckResourceAttrPair("testudo_app_rule.no_ssh", "source.0.ref", "testudo_host.guest", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_xdp_filter.edge", "syn_rate", "2000"),
			resource.TestCheckResourceAttr("testudo_app_rule.no_ssh", "action", "accept"),
		),
	))
}
