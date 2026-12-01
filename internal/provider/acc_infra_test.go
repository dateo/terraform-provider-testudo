// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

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
// the test (accForeignNode), what is polled is in TEST-NET-1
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

// TestAccSNMP: an SNMPv3 user and agent on an interface, and a profile
// Testudo polls devices with. snmp_profile has a version field of its own
// (v3 or v2c), apart from the object's revision in the ETag.
func TestAccSNMP(t *testing.T) {
	accNeeds(t, "credential", "snmp_user", "snmp_agent", "snmp_profile")
	node, dev := accForeignNode(t), accDevice("sn")
	user, agent, profile, cred := accName("snmpu"), accName("snmpd"), accName("v3"), accName("snmp")
	cfg := func(location, timeout string) string {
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
  location   = %[6]q
  contact    = "netops@example.org"
  enabled    = true
}

resource "testudo_snmp_profile" "v3" {
  name            = %[5]q
  version         = "v3"
  username        = "poller"
  security_level  = "authPriv"
  auth_protocol   = "SHA-256"
  priv_protocol   = "AES"
  auth_credential = testudo_credential.auth.id
  priv_credential = testudo_credential.priv.id
  timeout         = %[7]q
}
`, dev, node, user, agent, profile, location, timeout))
	}
	resource.Test(t, accLifecycle(t,
		cfg("rack 1", "5s"),
		cfg("rack 2", "10s"),
		[]string{"testudo_snmp_agent.mgmt", "testudo_snmp_profile.v3"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_snmp_profile.v3", "version", "v3"),
			resource.TestCheckTypeSetElemAttrPair("testudo_snmp_agent.mgmt", "users.*", "testudo_snmp_user.monitor", "id"),
			resource.TestCheckResourceAttrPair("testudo_snmp_user.monitor", "auth_credential", "testudo_credential.auth", "id"),
			accCheckNoSecretsInState("tfacc-auth-passphrase", "tfacc-priv-passphrase"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_snmp_agent.mgmt", "location", "rack 2"),
			// The update went through with If-Match from the ETag although
			// the body's version is "v3".
			resource.TestCheckResourceAttr("testudo_snmp_profile.v3", "timeout", "10s"),
			resource.TestCheckResourceAttr("testudo_snmp_profile.v3", "version", "v3"),
		),
	))
}

// TestAccNetworkInventory: a switch polled with a v2c profile, a
// discovery from it (disabled), a firmware baseline, a device class and a
// merge of two inventory devices.
func TestAccNetworkInventory(t *testing.T) {
	accNeeds(t, "credential", "snmp_profile", "network_device", "infra_discovery", "firmware_baseline", "device_class", "device_merge")
	profile, sw, disc, base, class, merge, cred := accName("v2c"), accName("sw"), accName("disc"), accName("fw"), accName("cls"), accName("merge"), accName("community")
	first, second := "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a01", "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a02"
	cfg := func(every, minimum, choice string) string {
		return accConfig(accPasswordCredential("community", cred, "tfacc-v2c-secret"), fmt.Sprintf(`
resource "testudo_snmp_profile" "v2c" {
  name                 = %[1]q
  version              = "v2c"
  community_credential = testudo_credential.community.id
}

resource "testudo_network_device" "sw" {
  name        = %[2]q
  match       = "02:00:5e:10:00:20"
  address     = "192.0.2.20"
  profile     = testudo_snmp_profile.v2c.id
  role        = "access"
  adapter     = "generic"
  allow_v2c   = true
  state_every = %[7]q
}

resource "testudo_infra_discovery" "lan" {
  name     = %[3]q
  seeds    = ["192.0.2.20"]
  networks = ["192.0.2.0/24"]
  profiles = [testudo_snmp_profile.v2c.id]
  every    = "1h"
}

resource "testudo_firmware_baseline" "c9300" {
  name            = %[4]q
  vendor          = "Cisco"
  models          = "C9300-*"
  minimum_version = %[8]q
  end_of_support  = "2030-12-31"
}

resource "testudo_device_class" "printer" {
  name         = %[5]q
  match        = "02:00:5e:10:00:21"
  class        = "printer"
  display_name = "Lab printer"
}

resource "testudo_device_merge" "pair" {
  name    = %[6]q
  devices = [%[10]q, %[11]q]
  choices = { name = %[9]q }
}
`, profile, sw, disc, base, class, merge, every, minimum, choice, first, second))
	}
	resource.Test(t, accLifecycle(t,
		cfg("5m", "17.9.4", first),
		cfg("10m", "17.12.1", second),
		[]string{"testudo_network_device.sw", "testudo_firmware_baseline.c9300", "testudo_device_merge.pair"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_network_device.sw", "profile", "testudo_snmp_profile.v2c", "id"),
			resource.TestCheckResourceAttr("testudo_snmp_profile.v2c", "version", "v2c"),
			resource.TestCheckResourceAttr("testudo_device_merge.pair", "devices.#", "2"),
			accCheckNoSecretsInState("tfacc-v2c-secret"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_network_device.sw", "state_every", "10m"),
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
