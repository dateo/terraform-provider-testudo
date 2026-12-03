// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6c of #9: AAA and NAC. The directories' old
// inline secrets are credentials now; an OIDC provider's client secret
// goes to the node's secret store by oidc/client-secret and is write-only.

// TestAccDirectories: LDAP, RADIUS and TACACS+ servers that authenticate
// with credentials, and an OIDC provider whose client secret is rotated.
func TestAccDirectories(t *testing.T) {
	accNeeds(t, "credential", "ldap_directory", "radius_server", "tacacs_server", "oidc_provider")
	ldap, radius, tacacs, oidc, cred := accName("ldap"), accName("radius"), accName("tacacs"), accName("oidc"), accName("cred")
	first, second := "tfacc-"+accName("s1"), "tfacc-"+accName("s2")
	cfg := func(secret string, version int, base string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_credential" "bind" {
  name             = "%[5]s-bind"
  type             = "password"
  value_wo         = "tfacc-bind-password"
  value_wo_version = 1
}

resource "testudo_credential" "shared" {
  name             = "%[5]s-shared"
  type             = "psk"
  value_wo         = "tfacc-shared-secret"
  value_wo_version = 1
}

resource "testudo_ldap_directory" "ad" {
  name       = %[1]q
  url        = "ldaps://198.51.100.10"
  bind_dn    = "CN=testudo,OU=Services,DC=example,DC=org"
  user_base  = %[8]q
  credential = testudo_credential.bind.id
}

resource "testudo_radius_server" "r" {
  name       = %[2]q
  servers    = ["198.51.100.11:1812"]
  credential = testudo_credential.shared.id
}

resource "testudo_tacacs_server" "t" {
  name       = %[3]q
  servers    = ["198.51.100.12:49"]
  credential = testudo_credential.shared.id
}

resource "testudo_oidc_provider" "idp" {
  name              = %[4]q
  issuer            = "https://idp.example.org"
  client_id         = "testudo"
  redirect_url      = "https://fw.example.org/oidc/callback"
  secret_wo         = %[6]q
  secret_wo_version = %[7]d
}
`, ldap, radius, tacacs, oidc, cred, secret, version, base))
	}
	resource.Test(t, accLifecycle(t,
		cfg(first, 1, "OU=People,DC=example,DC=org"),
		cfg(second, 2, "OU=Staff,DC=example,DC=org"),
		[]string{"testudo_ldap_directory.ad", "testudo_oidc_provider.idp"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_ldap_directory.ad", "credential", "testudo_credential.bind", "id"),
			resource.TestCheckResourceAttrPair("testudo_tacacs_server.t", "credential", "testudo_credential.shared", "id"),
			accCheckNoSecretsInState(first),
			accCheckSecretKept(t, "oidc-providers", "testudo_oidc_provider.idp", "client_secret_ref"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ldap_directory.ad", "user_base", "OU=Staff,DC=example,DC=org"),
			resource.TestCheckResourceAttr("testudo_oidc_provider.idp", "secret_wo_version", "2"),
			accCheckNoSecretsInState(first, second),
			accCheckSecretKept(t, "oidc-providers", "testudo_oidc_provider.idp", "client_secret_ref"),
		),
	))
}

// TestAccNAC: a role in a zone, a policy that gives it, a RADIUS client (a
// switch) with its shared secret in a credential, a scope over the zone,
// and an endpoint by MAC. FreeRADIUS is not in the test image, so the
// RADIUS client and the scope belong to a node made for the test.
func TestAccNAC(t *testing.T) {
	accNeeds(t, "credential", "nac_role", "nac_policy", "nac_endpoint")
	node := accForeignNode(t)
	zone, role, pol, client, scope, ep, cred := accName("iot"), accName("iot"), accName("pol"), accName("sw"), accName("scope"), accName("cam"), accName("psk")
	cfg := func(mode string, note string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "iot" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_nac_role" "iot" {
  name = %[2]q
  zone = testudo_zone.iot.id
}

resource "testudo_nac_policy" "iot" {
  name   = %[3]q
  result = "role"
  role   = testudo_nac_role.iot.id
}

resource "testudo_credential" "sw" {
  name             = %[7]q
  type             = "psk"
  value_wo         = "tfacc-radius-secret"
  value_wo_version = 1
}

resource "testudo_radius_client" "sw" {
  name      = %[4]q
  scope     = %[8]q
  addresses = ["198.51.100.20"]
  secret    = testudo_credential.sw.id
  vendor    = "generic"
}

resource "testudo_nac_scope" "iot" {
  name         = %[5]q
  scope        = %[8]q
  applies      = "zone"
  zone         = testudo_zone.iot.id
  mode         = %[9]q
  default_role = testudo_nac_role.iot.id
}

resource "testudo_nac_endpoint" "cam" {
  name = %[6]q
  mac  = "02:00:5e:10:00:99"
  note = %[10]q
}
`, zone, role, pol, client, scope, ep, cred, node, mode, note))
	}
	resource.Test(t, accLifecycle(t,
		cfg("monitor", "lobby camera"),
		cfg("enforce", "lobby camera, moved"),
		[]string{"testudo_nac_scope.iot", "testudo_nac_endpoint.cam"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_nac_policy.iot", "role", "testudo_nac_role.iot", "id"),
			resource.TestCheckResourceAttrPair("testudo_radius_client.sw", "secret", "testudo_credential.sw", "id"),
			resource.TestCheckResourceAttr("testudo_nac_endpoint.cam", "mac", "02:00:5e:10:00:99"),
		),
		resource.TestCheckResourceAttr("testudo_nac_scope.iot", "mode", "enforce"),
	))
}

// TestAccCaptivePortal: a guest portal on a zone with vouchers and terms,
// and a batch of vouchers for it.
func TestAccCaptivePortal(t *testing.T) {
	accNeeds(t, "captive_portal", "voucher_batch")
	node := accForeignNode(t)
	zone, portal, batch := accName("guest"), accName("portal"), accName("vouchers")
	cfg := func(duration string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "guest" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_captive_portal" "guests" {
  name    = %[2]q
  scope   = %[4]q
  zones   = [testudo_zone.guest.id]
  methods = ["vouchers", "terms"]
}

resource "testudo_voucher_batch" "today" {
  name          = %[3]q
  portal        = testudo_captive_portal.guests.id
  voucher_count = 5
  duration      = %[5]q
}
`, zone, portal, batch, node, duration))
	}
	resource.Test(t, accLifecycle(t,
		cfg("24h"),
		cfg("48h"),
		[]string{"testudo_voucher_batch.today"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_voucher_batch.today", "portal", "testudo_captive_portal.guests", "id"),
			resource.TestCheckResourceAttr("testudo_voucher_batch.today", "voucher_count", "5"),
		),
		resource.TestCheckResourceAttr("testudo_voucher_batch.today", "duration", "48h"),
	))
}
