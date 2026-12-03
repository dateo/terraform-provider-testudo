// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 4 of #9: services (dhcp_scope, dns_resolver,
// dns_record, ntp_service, router_advert). Their stages drive Kea,
// Unbound, chrony and radvd, which the minimal test image does not have, so
// as in the network tests every object is scoped to a node made for the
// test (accForeignNode): Testudo stores and checks them, no stage applies
// them. On a real cluster these tests skip.

// accServiceIface is an interface of the test node with an IPv4 and an IPv6
// network, for services to serve on.
func accServiceIface(node, dev string) string {
	return fmt.Sprintf(`
resource "testudo_interface" "lan" {
  name      = %[1]q
  device    = %[1]q
  scope     = %[2]q
  addresses = ["198.51.100.1/24", "2001:db8:1::1/64"]
  enabled   = true
}
`, dev, node)
}

func TestAccDHCPScope(t *testing.T) {
	node, dev, host, scope := accForeignNode(t), accDevice("dh"), accName("printer"), accName("dhcp")
	cfg := func(lease int, pool string) string {
		return accConfig(accServiceIface(node, dev), fmt.Sprintf(`
resource "testudo_host" "printer" {
  name      = %[1]q
  addresses = ["198.51.100.50"]
  mac       = "02:00:5e:10:00:50"
}

resource "testudo_dhcp_scope" "s" {
  name          = %[2]q
  scope         = %[3]q
  interface     = testudo_interface.lan.id
  subnet        = "198.51.100.0/24"
  pools         = [%[5]q]
  router        = "198.51.100.1"
  dns_servers   = ["198.51.100.1"]
  domain        = "lan.example.org"
  lease_seconds = %[4]d
  enabled       = true
  reservations = [
    { host = testudo_host.printer.id },
    { address = "198.51.100.60", mac = "02:00:5e:10:00:60", hostname = "scanner" },
  ]
}
`, host, scope, node, lease, pool))
	}
	resource.Test(t, accLifecycle(t,
		cfg(3600, "198.51.100.100-198.51.100.199"),
		cfg(7200, "198.51.100.100-198.51.100.249"),
		[]string{"testudo_dhcp_scope.s"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_dhcp_scope.s", "interface", "testudo_interface.lan", "id"),
			resource.TestCheckResourceAttrPair("testudo_dhcp_scope.s", "reservations.0.host", "testudo_host.printer", "id"),
			resource.TestCheckResourceAttr("testudo_dhcp_scope.s", "reservations.1.mac", "02:00:5e:10:00:60"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_dhcp_scope.s", "lease_seconds", "7200"),
			resource.TestCheckResourceAttr("testudo_dhcp_scope.s", "pools.0", "198.51.100.100-198.51.100.249"),
		),
	))
}

// TestAccDNS covers a forwarding resolver on the interface, records with a
// value, a record that publishes a host, and a CNAME.
func TestAccDNS(t *testing.T) {
	node, dev, web := accForeignNode(t), accDevice("dn"), accName("web")
	res, a, pub, cname := accName("resolver"), accName("a"), accName("pub"), accName("cname")
	cfg := func(ttl int, upstream string) string {
		return accConfig(accServiceIface(node, dev), fmt.Sprintf(`
resource "testudo_host" "web" {
  name      = %[1]q
  addresses = ["198.51.100.80"]
}

resource "testudo_dns_resolver" "r" {
  name         = %[2]q
  scope        = %[6]q
  mode         = "forward"
  upstreams    = [%[8]q]
  interfaces   = [testudo_interface.lan.id]
  allow_from   = ["198.51.100.0/24"]
  local_domain = "lan.example.org"
  dnssec       = true
  enabled      = true
  domain_forwards = [
    { domain = "corp.example.org", servers = ["198.51.100.54"] },
  ]
}

resource "testudo_dns_record" "a" {
  name  = %[3]q
  scope = %[6]q
  host  = "printer.lan.example.org"
  type  = "A"
  value = "198.51.100.50"
  ttl   = %[7]d
}

resource "testudo_dns_record" "pub" {
  name        = %[4]q
  scope       = %[6]q
  host        = "www.lan.example.org"
  type        = "A"
  target_host = testudo_host.web.id
}

resource "testudo_dns_record" "cname" {
  name  = %[5]q
  scope = %[6]q
  host  = "intranet.lan.example.org"
  type  = "CNAME"
  value = "www.lan.example.org"
}
`, web, res, a, pub, cname, node, ttl, upstream))
	}
	resource.Test(t, accLifecycle(t,
		cfg(300, "198.51.100.53"),
		cfg(600, "198.51.100.153"),
		[]string{"testudo_dns_resolver.r", "testudo_dns_record.a"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_dns_resolver.r", "domain_forwards.0.servers.0", "198.51.100.54"),
			resource.TestCheckResourceAttrPair("testudo_dns_record.pub", "target_host", "testudo_host.web", "id"),
			resource.TestCheckResourceAttr("testudo_dns_record.cname", "value", "www.lan.example.org"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_dns_record.a", "ttl", "600"),
			resource.TestCheckResourceAttr("testudo_dns_resolver.r", "upstreams.0", "198.51.100.153"),
		),
	))
}

// TestAccNTPAndRouterAdvert covers a time service for the LAN and router
// advertisements for its IPv6 network.
func TestAccNTPAndRouterAdvert(t *testing.T) {
	node, dev, ntp, ra := accForeignNode(t), accDevice("nt"), accName("ntp"), accName("ra")
	cfg := func(pool, mode string) string {
		return accConfig(accServiceIface(node, dev), fmt.Sprintf(`
resource "testudo_ntp_service" "n" {
  name       = %[1]q
  scope      = %[3]q
  pools      = [%[4]q]
  interfaces = [testudo_interface.lan.id]
  allow_from = ["198.51.100.0/24"]
  enabled    = true
}

resource "testudo_router_advert" "r" {
  name      = %[2]q
  scope     = %[3]q
  interface = testudo_interface.lan.id
  mode      = %[5]q
  prefixes  = ["2001:db8:1::/64"]
  dns       = ["2001:db8:1::1"]
  domains   = ["lan.example.org"]
  enabled   = true
}
`, ntp, ra, node, pool, mode))
	}
	resource.Test(t, accLifecycle(t,
		cfg("0.pool.ntp.org", "slaac"),
		cfg("1.pool.ntp.org", "stateless"),
		[]string{"testudo_ntp_service.n", "testudo_router_advert.r"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ntp_service.n", "pools.0", "0.pool.ntp.org"),
			resource.TestCheckResourceAttrPair("testudo_router_advert.r", "interface", "testudo_interface.lan", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ntp_service.n", "pools.0", "1.pool.ntp.org"),
			resource.TestCheckResourceAttr("testudo_router_advert.r", "mode", "stateless"),
		),
	))
}
