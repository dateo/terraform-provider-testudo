// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6e of #9: infrastructure. Most of these kinds
// make Testudo act: poll devices, scan, export logs, fence nodes. The
// tests keep them inert: what runs on a node belongs to a node made for
// the test (accForeignNode), what is scanned or reached is in TEST-NET-1
// (192.0.2.0/24), and what can be disabled is (enabled is left unset).
// Every password is a credential; the old inline fields are hidden.

// accPasswordCredential is a credential of type password.
func accPasswordCredential(label, name, value string) string {
	return fmt.Sprintf(`
resource "testudo_credential" %[1]q {
  name             = %[2]q
  type             = "password"
  value_wo         = %[3]q
  value_wo_version = 1
}
`, label, name, value)
}

// TestAccSNMP: an SNMPv3 user and an agent on an interface. Profiles,
// devices and discoveries are in TestAccSNMPInventory.
func TestAccSNMP(t *testing.T) {
	accNeeds(t, "credential", "snmp_user", "snmp_agent")
	node, dev := accForeignNode(t), accDevice("sn")
	user, agent, cred := accName("snmpu"), accName("snmpd"), accName("snmp")
	cfg := func(location, contact string) string {
		return accConfig(
			accPasswordCredential("auth", cred+"-auth", "tfacc-auth-passphrase"),
			accPasswordCredential("priv", cred+"-priv", "tfacc-priv-passphrase"),
			fmt.Sprintf(`
resource "testudo_interface" "mgmt" {
  name      = %[1]q
  device    = %[1]q
  scope     = %[2]q
  addresses = ["198.51.100.1/24"]
  enabled   = true
}

resource "testudo_snmp_user" "monitor" {
  name            = %[3]q
  username        = "monitor"
  auth_credential = testudo_credential.auth.id
  priv_credential = testudo_credential.priv.id
}

resource "testudo_snmp_agent" "mgmt" {
  name       = %[4]q
  scope      = %[2]q
  interfaces = [testudo_interface.mgmt.id]
  allow_from = ["198.51.100.0/24"]
  users      = [testudo_snmp_user.monitor.id]
  location   = %[5]q
  contact    = %[6]q
  enabled    = true
}
`, dev, node, user, agent, location, contact))
	}
	resource.Test(t, accLifecycle(t,
		cfg("rack 1", "netops@example.org"),
		cfg("rack 2", "noc@example.org"),
		[]string{"testudo_snmp_agent.mgmt"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckTypeSetElemAttrPair("testudo_snmp_agent.mgmt", "users.*", "testudo_snmp_user.monitor", "id"),
			resource.TestCheckResourceAttrPair("testudo_snmp_user.monitor", "auth_credential", "testudo_credential.auth", "id"),
			accCheckNoSecretsInState("tfacc-auth-passphrase", "tfacc-priv-passphrase"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_snmp_agent.mgmt", "location", "rack 2"),
			resource.TestCheckResourceAttr("testudo_snmp_agent.mgmt", "contact", "noc@example.org"),
		),
	))
}

// TestAccNetworkInventory: a firmware baseline, a device class and a
// merge of two inventory devices. (network_device and infra_discovery need
// an SNMP profile, which waits for dateo/testudo#46.)
func TestAccNetworkInventory(t *testing.T) {
	accNeeds(t, "firmware_baseline", "device_class", "device_merge")
	base, class, merge := accName("fw"), accName("cls"), accName("merge")
	first, second := "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a01", "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a02"
	cfg := func(minimum, display, choice string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_firmware_baseline" "c9300" {
  name            = %[1]q
  vendor          = "Cisco"
  models          = "C9300-*"
  minimum_version = %[4]q
  end_of_support  = "2030-12-31"
}

resource "testudo_device_class" "printer" {
  name         = %[2]q
  match        = "02:00:5e:10:00:21"
  class        = "printer"
  display_name = %[5]q
}

resource "testudo_device_merge" "pair" {
  name    = %[3]q
  devices = [%[7]q, %[8]q]
  choices = { name = %[6]q }
}
`, base, class, merge, minimum, display, choice, first, second))
	}
	resource.Test(t, accLifecycle(t,
		cfg("17.9.4", "Lab printer", first),
		cfg("17.12.1", "Lab printer, floor 2", second),
		[]string{"testudo_firmware_baseline.c9300", "testudo_device_class.printer", "testudo_device_merge.pair"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_device_class.printer", "class", "printer"),
			resource.TestCheckResourceAttr("testudo_device_merge.pair", "devices.#", "2"),
			resource.TestCheckResourceAttr("testudo_device_merge.pair", "choices.name", first),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_firmware_baseline.c9300", "minimum_version", "17.12.1"),
			resource.TestCheckResourceAttr("testudo_device_merge.pair", "choices.name", second),
		),
	))
}

// TestAccOperations: a scan schedule and a log export on the test node, a
// UniFi controller, and a fence device for the test node; all disabled.
func TestAccOperations(t *testing.T) {
	accNeeds(t, "credential", "scan_schedule", "log_export", "wireless_controller", "fence_device")
	node := accForeignNode(t)
	// A scope names the node as node:<id>; a reference to it is the id.
	nodeID := strings.TrimPrefix(node, "node:")
	scan, logs, wlc, fence, cred := accName("scan"), accName("syslog"), accName("unifi"), accName("fence"), accName("ops")
	cfg := func(every, action string) string {
		return accConfig(accPasswordCredential("ops", cred, "tfacc-ops-password"), fmt.Sprintf(`
resource "testudo_scan_schedule" "lan" {
  name    = %[1]q
  scope   = %[5]q
  target  = "192.0.2.0/24"
  profile = "ping"
  every   = %[6]q
}

resource "testudo_log_export" "siem" {
  name       = %[2]q
  scope      = %[5]q
  address    = "192.0.2.30:514"
  transport  = "udp"
  format     = "rfc5424"
  categories = ["firewall", "audit"]
  facility   = "local4"
}

resource "testudo_wireless_controller" "unifi" {
  name                = %[3]q
  scope               = %[5]q
  type                = "unifi"
  url                 = "https://unifi.example.org:8443"
  username            = "testudo"
  password_credential = testudo_credential.ops.id
  every               = "5m"
}

resource "testudo_fence_device" "bmc" {
  name       = %[4]q
  node       = %[8]q
  type       = "redfish"
  address    = "https://192.0.2.40"
  username   = "admin"
  credential = testudo_credential.ops.id
  action     = %[7]q
}
`, scan, logs, wlc, fence, node, every, action, nodeID))
	}
	resource.Test(t, accLifecycle(t,
		cfg("24h", "off"),
		cfg("12h", "reboot"),
		[]string{"testudo_scan_schedule.lan", "testudo_fence_device.bmc"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_fence_device.bmc", "node", nodeID),
			resource.TestCheckResourceAttrPair("testudo_wireless_controller.unifi", "password_credential", "testudo_credential.ops", "id"),
			resource.TestCheckResourceAttr("testudo_log_export.siem", "categories.#", "2"),
			accCheckNoSecretsInState("tfacc-ops-password"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_scan_schedule.lan", "every", "12h"),
			resource.TestCheckResourceAttr("testudo_fence_device.bmc", "action", "reboot"),
		),
	))
}
