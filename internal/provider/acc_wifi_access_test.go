// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Acceptance tests for group 7: Wi-Fi, access workflows and SNMP
// inventory. Radios and networks belong to nodes made for the test
// (accForeignNode), so nothing sends; what is polled is in TEST-NET-1
// (192.0.2.0/24), and what can be disabled is.

// TestAccWiFi: a radio and a WPA2/WPA3 network on each of two nodes of one
// site, and a roaming group across both networks. The update leaves what
// the group needs the same (SSID, security, credential, isolation): each
// network is written alone, and Testudo refuses a group whose networks
// differ in between.
func TestAccWiFi(t *testing.T) {
	accNeeds(t, "credential", "wifi_radio", "wifi_network", "wifi_roaming_group")
	nodeA, site := accForeignNodeAndSite(t)
	nodeB := accSecondNode(t, site)
	cred, radio, network, group := accName("wifipsk"), accName("radio"), accName("wifi"), accName("roam")
	cfg := func(channel int, maxClients, extra string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_credential" "psk" {
  name             = %[1]q
  type             = "psk"
  value_wo         = "tfacc-wifi-passphrase"
  value_wo_version = 1
}

resource "testudo_wifi_radio" "a" {
  name    = "%[2]s-a"
  scope   = %[5]q
  device  = "wlan0"
  band    = "5ghz"
  channel = %[7]d
  country = "DE"
}

resource "testudo_wifi_radio" "b" {
  name    = "%[2]s-b"
  scope   = %[6]q
  device  = "wlan0"
  band    = "5ghz"
  channel = 44
  country = "DE"
}

resource "testudo_wifi_network" "a" {
  name       = "%[3]s-a"
  scope      = %[5]q
  radio      = testudo_wifi_radio.a.id
  ssid       = "tfacc-office"
  security   = "wpa2-wpa3"
  credential = testudo_credential.psk.id
%[8]s}

resource "testudo_wifi_network" "b" {
  name       = "%[3]s-b"
  scope      = %[6]q
  radio      = testudo_wifi_radio.b.id
  ssid       = "tfacc-office"
  security   = "wpa2-wpa3"
  credential = testudo_credential.psk.id
%[8]s}

resource "testudo_wifi_roaming_group" "g" {
  name            = %[4]q
  scope           = %[9]q
  networks = [testudo_wifi_network.a.id, testudo_wifi_network.b.id]
%[10]s}
`, cred, radio, network, group, nodeA, nodeB, channel, maxClients, site, extra))
	}
	resource.Test(t, accLifecycle(t,
		cfg(36, "", ""),
		cfg(40, "  max_clients = 20\n", "  no_fast_roaming = true\n"),
		[]string{"testudo_wifi_radio.a", "testudo_wifi_network.a", "testudo_wifi_roaming_group.g"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_wifi_network.a", "radio", "testudo_wifi_radio.a", "id"),
			resource.TestCheckResourceAttrPair("testudo_wifi_network.a", "credential", "testudo_credential.psk", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_wifi_roaming_group.g", "networks.*", "testudo_wifi_network.b", "id"),
			resource.TestCheckNoResourceAttr("testudo_wifi_network.a", "passphrase"),
			accCheckNoSecretsInState("tfacc-wifi-passphrase"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_wifi_radio.a", "channel", "40"),
			resource.TestCheckResourceAttr("testudo_wifi_network.b", "max_clients", "20"),
			resource.TestCheckResourceAttr("testudo_wifi_roaming_group.g", "no_fast_roaming", "true"),
		),
	))
}

// accSecondNode adds another node to the site of accForeignNodeAndSite.
func accSecondNode(t *testing.T, site string) string {
	t.Helper()
	name := accName("node")
	id := accCreate(t, "cluster-nodes", client.Object{
		"name": name, "hostname": name + ".invalid", "address": "192.0.2.251",
		"site": strings.TrimPrefix(site, "site:"), "scope": "global",
	})
	t.Cleanup(func() { accDelete(t, "cluster-nodes", id) })
	return "node:" + id
}

// TestAccAccessWorkflow: an access policy whose workflow has a time step
// closed by a holiday calendar, and a disabled MDM connection.
func TestAccAccessWorkflow(t *testing.T) {
	accNeeds(t, "user", "access_resource", "access_policy", "holiday_calendar", "credential", "mdm_connection")
	user, res, pol, cal, cred, mdm := accName("alice"), accName("res"), accName("pol"), accName("cal"), accName("mdmkey"), accName("mdm")
	cfg := func(region, end, duration, clientID string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_user" "alice" {
  name     = %[1]q
  username = %[1]q
  source   = "local"
}

resource "testudo_access_resource" "ssh" {
  name     = %[2]q
  type     = "network"
  protocol = "tcp"
  ports    = "22"
  target   = "198.51.100.90"
  reach    = "direct"
}

resource "testudo_holiday_calendar" "cal" {
  name    = %[4]q
  regions = [%[7]q]
  closed  = ["2026-12-23..2027-01-02"]
}

resource "testudo_access_policy" "p" {
  name     = %[3]q
  resource = testudo_access_resource.ssh.id
  steps = [
    { type = "who", users = [testudo_user.alice.id] },
    { type = "time", days = ["mon", "tue", "wed", "thu", "fri"], start_time = "07:00", end_time = %[8]q,
      time_zone = "Europe/Berlin", calendar = testudo_holiday_calendar.cal.id },
    { type = "approval" },
    { type = "grant", max_duration = %[9]q },
  ]
}

resource "testudo_credential" "mdm" {
  name             = %[5]q
  type             = "password"
  value_wo         = "tfacc-mdm-client-secret"
  value_wo_version = 1
}

resource "testudo_mdm_connection" "intune" {
  name       = %[6]q
  type       = "intune"
  tenant_id  = "00000000-0000-4000-8000-0000000000a1"
  client_id  = %[10]q
  credential = testudo_credential.mdm.id
}
`, user, res, pol, cal, cred, mdm, region, end, duration, clientID))
	}
	resource.Test(t, accLifecycle(t,
		cfg("DE-BY", "18:00", "1h", "00000000-0000-4000-8000-0000000000b2"),
		cfg("DE-BW", "19:00", "2h", "00000000-0000-4000-8000-0000000000c3"),
		[]string{"testudo_holiday_calendar.cal", "testudo_access_policy.p", "testudo_mdm_connection.intune"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckTypeSetElemAttrPair("testudo_access_policy.p", "steps.0.users.*", "testudo_user.alice", "id"),
			resource.TestCheckResourceAttrPair("testudo_access_policy.p", "steps.1.calendar", "testudo_holiday_calendar.cal", "id"),
			resource.TestCheckResourceAttrPair("testudo_mdm_connection.intune", "credential", "testudo_credential.mdm", "id"),
			accCheckNoSecretsInState("tfacc-mdm-client-secret"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_holiday_calendar.cal", "regions.0", "DE-BW"),
			resource.TestCheckResourceAttr("testudo_access_policy.p", "steps.1.end_time", "19:00"),
			resource.TestCheckResourceAttr("testudo_access_policy.p", "steps.3.max_duration", "2h"),
			resource.TestCheckResourceAttr("testudo_mdm_connection.intune", "client_id", "00000000-0000-4000-8000-0000000000c3"),
		),
	))
}

// TestAccSignInSettings: the one global sign-in settings object. It never
// requires a second factor here: the test's own sign-in must keep working.
func TestAccSignInSettings(t *testing.T) {
	accNeeds(t, "sign_in_settings")
	name := accName("signin")
	cfg := func(sources string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_sign_in_settings" "s" {
  name        = %[1]q
  mfa_sources = %[2]s
}
`, name, sources))
	}
	resource.Test(t, accLifecycle(t,
		cfg(`["local"]`),
		cfg(`["local", "ldap"]`),
		[]string{"testudo_sign_in_settings.s"},
		resource.TestCheckResourceAttr("testudo_sign_in_settings.s", "mfa_sources.0", "local"),
		resource.TestCheckResourceAttr("testudo_sign_in_settings.s", "mfa_sources.1", "ldap"),
	))
}

// TestAccSNMPInventory: an SNMPv3 profile, a network device polled with it
// and a disabled discovery on a node made for the test.
func TestAccSNMPInventory(t *testing.T) {
	accNeeds(t, "credential", "snmp_profile", "network_device", "infra_discovery")
	node := accForeignNode(t)
	cred, profile, device, disc := accName("snmp"), accName("prof"), accName("dev"), accName("disc")
	cfg := func(auth, role, every string) string {
		return accConfig(
			accPasswordCredential("auth", cred+"-auth", "tfacc-auth-passphrase"),
			accPasswordCredential("priv", cred+"-priv", "tfacc-priv-passphrase"),
			fmt.Sprintf(`
resource "testudo_snmp_profile" "v3" {
  name            = %[1]q
  snmp_version    = "v3"
  username        = "testudo"
  auth_protocol   = %[5]q
  auth_credential = testudo_credential.auth.id
  priv_credential = testudo_credential.priv.id
}

resource "testudo_network_device" "sw" {
  name    = %[2]q
  address = "192.0.2.2"
  match   = "192.0.2.2"
  profile = testudo_snmp_profile.v3.id
  role    = %[6]q
}

resource "testudo_infra_discovery" "d" {
  name     = %[3]q
  scope    = %[4]q
  seeds    = ["192.0.2.0/28"]
  profiles = [testudo_snmp_profile.v3.id]
  every    = %[7]q
}
`, profile, device, disc, node, auth, role, every))
	}
	resource.Test(t, accLifecycle(t,
		cfg("SHA-256", "access", "15m"),
		cfg("SHA-512", "core", "30m"),
		[]string{"testudo_snmp_profile.v3", "testudo_network_device.sw", "testudo_infra_discovery.d"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_network_device.sw", "profile", "testudo_snmp_profile.v3", "id"),
			accCheckNoSecretsInState("tfacc-auth-passphrase", "tfacc-priv-passphrase"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_snmp_profile.v3", "auth_protocol", "SHA-512"),
			resource.TestCheckResourceAttr("testudo_network_device.sw", "role", "core"),
			resource.TestCheckResourceAttr("testudo_infra_discovery.d", "every", "30m"),
		),
	))
}
