// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Acceptance tests for group 3 of #9: WireGuard and IPsec. Testudo's
// secrets rule: private and preshared keys never reach Terraform state.
// As in the network tests, the tunnels are scoped to a node that is not
// the test target, so none is configured in the test container.

var wgKeyRE = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)

// accCheckSecretKept reads an object through the API and checks that
// Testudo still holds the secret field (it answers with the mask).
func accCheckSecretKept(t *testing.T, seg, resourceName, field string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not in state", resourceName)
		}
		ctx, cancel := accCtx()
		defer cancel()
		obj, _, err := accClient(t).Objects(seg).Get(ctx, rs.Primary.ID)
		if err != nil {
			return err
		}
		if obj[field] != secretMask {
			return fmt.Errorf("%s: Testudo no longer holds %s (answer %v)", resourceName, field, obj[field])
		}
		return nil
	}
}

// TestAccWireGuard: the provider has Testudo make the tunnel's key
// (wg/tunnel-key), so the private key stays on the node; the public key
// reaches state, key_ref does not, and an update keeps the key.
func TestAccWireGuard(t *testing.T) {
	node, dev, zone, tunnel, peer := accForeignNode(), accDevice("wg"), accName("vpn"), accName("wg"), accName("peer")
	cfg := func(port, keepalive int) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "vpn" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_wg_tunnel" "t" {
  name          = %[2]q
  device        = %[3]q
  scope         = %[4]q
  mode          = "road_warrior"
  zone          = testudo_zone.vpn.id
  addresses     = ["10.99.0.1/24"]
  listen_port   = %[6]d
  endpoint      = "vpn.example.org:%[6]d"
  dns           = ["10.99.0.1"]
  client_routes = ["10.20.0.0/16"]
  enabled       = true
}

resource "testudo_wg_peer" "p" {
  name        = %[5]q
  scope       = %[4]q
  tunnel      = testudo_wg_tunnel.t.id
  public_key  = "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="
  allowed_ips = ["10.99.0.10/32"]
  keepalive   = %[7]d
  enabled     = true
}
`, zone, tunnel, dev, node, peer, port, keepalive))
	}
	resource.Test(t, accLifecycle(t,
		cfg(51820, 15),
		cfg(51821, 25),
		[]string{"testudo_wg_tunnel.t", "testudo_wg_peer.p"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestMatchResourceAttr("testudo_wg_tunnel.t", "public_key", wgKeyRE),
			resource.TestCheckResourceAttrPair("testudo_wg_peer.p", "tunnel", "testudo_wg_tunnel.t", "id"),
			accCheckNoSecretsInState(),
			accCheckSecretKept(t, "wg-tunnels", "testudo_wg_tunnel.t", "key_ref"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_wg_tunnel.t", "listen_port", "51821"),
			resource.TestCheckResourceAttr("testudo_wg_peer.p", "keepalive", "25"),
			accCheckNoSecretsInState(),
			// The update sent the mask: the tunnel kept its private key.
			accCheckSecretKept(t, "wg-tunnels", "testudo_wg_tunnel.t", "key_ref"),
		),
	))
}

// TestAccIPsecTunnel: a tunnel authenticated by a pre-shared key in a
// credential. The credential is made through the API before the test, as
// an operator would in the console, so the key is in Testudo only.
func TestAccIPsecTunnel(t *testing.T) {
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests run with %s=1", resource.EnvTfAcc)
	}
	testAccPreCheck(t)
	credID := accCreate(t, "credentials", client.Object{
		"name": accName("psk"), "type": "psk", "scope": "global", "value": "tfacc-" + accName("secret"),
	})
	t.Cleanup(func() { accDelete(t, "credentials", credID) })

	node, dev, name := accForeignNode(), accDevice("ip"), accName("ipsec")
	ifID := 1000 + rand.IntN(60000) //nolint:gosec // a test id, not a secret
	cfg := func(remote string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_ipsec_tunnel" "t" {
  name            = %[1]q
  device          = %[2]q
  scope           = %[3]q
  interface_id    = %[4]d
  credential      = %[5]q
  remote_address  = %[6]q
  remote_networks = ["10.80.0.0/16"]
  local_networks  = ["10.20.0.0/16"]
  start_action    = "trap"
  ike_proposals   = ["aes256gcm16-prfsha384-ecp384"]
  esp_proposals   = ["aes256gcm16-ecp384"]
  dpd_delay       = "30s"
  enabled         = true
}
`, name, dev, node, ifID, credID, remote))
	}
	resource.Test(t, accLifecycle(t,
		cfg("203.0.113.10"),
		cfg("203.0.113.20"),
		[]string{"testudo_ipsec_tunnel.t"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ipsec_tunnel.t", "credential", credID),
			accCheckNoSecretsInState(),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ipsec_tunnel.t", "remote_address", "203.0.113.20"),
			accCheckNoSecretsInState(),
		),
	))
}
