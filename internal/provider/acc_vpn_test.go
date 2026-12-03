// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Acceptance tests for group 3 of #9: WireGuard and IPsec. Testudo's
// secrets rule: private and preshared keys never reach Terraform state.
// As in the network tests, the tunnels are scoped to a node that is not
// the test target, so none is configured in the test container.

var wgKeyRE = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)

// accCheckSecretKept reads an object through the API and checks that
// Testudo still holds the reference field (the name of its secret-store
// entry, such as key_ref): it answers with the mask.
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
	node, dev, zone, tunnel, peer := accForeignNode(t), accDevice("wg"), accName("vpn"), accName("wg"), accName("peer")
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
// testudo_credential. The key is write-only: it goes to Testudo's secret
// store and never into state.
func TestAccIPsecTunnel(t *testing.T) {
	node := accForeignNode(t) // first: it skips without TF_ACC or on a cluster
	dev, name, cred := accDevice("ip"), accName("ipsec"), accName("psk")
	psk := "tfacc-" + accName("key")
	ifID := 1000 + rand.IntN(60000) //nolint:gosec // a test id, not a secret
	cfg := func(remote string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_credential" "psk" {
  name             = %[7]q
  type             = "psk"
  value_wo         = %[8]q
  value_wo_version = 1
}

resource "testudo_ipsec_tunnel" "t" {
  name            = %[1]q
  device          = %[2]q
  scope           = %[3]q
  interface_id    = %[4]d
  credential      = testudo_credential.psk.id
  remote_address  = %[6]q
  remote_networks = ["10.80.0.0/16"]
  local_networks  = ["10.20.0.0/16"]
  start_action    = "trap"
  ike_proposals   = ["aes256gcm16-prfsha384-ecp384"]
  esp_proposals   = ["aes256gcm16-ecp384"]
  dpd_delay       = "30s"
  enabled         = true
}
`, name, dev, node, ifID, "", remote, cred, psk))
	}
	tc := accLifecycle(t,
		cfg("203.0.113.10"),
		cfg("203.0.113.20"),
		[]string{"testudo_ipsec_tunnel.t"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_ipsec_tunnel.t", "credential", "testudo_credential.psk", "id"),
			resource.TestCheckResourceAttr("testudo_credential.psk", "value_set", "true"),
			accCheckNoSecretsInState(psk),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_ipsec_tunnel.t", "remote_address", "203.0.113.20"),
			accCheckNoSecretsInState(psk),
		),
	)
	resource.Test(t, tc)
}

// TestAccCredential: a credential's value is write-only. Testudo reports
// that it holds one (value_set), the state never has it, and a new
// value_wo_version replaces it.
func TestAccCredential(t *testing.T) {
	accNeeds(t, "credential")
	name := accName("cred")
	first, second := "tfacc-"+accName("v1"), "tfacc-"+accName("v2")
	cfg := func(value string, version int, desc string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_credential" "c" {
  name             = %q
  type             = "basic"
  username         = "svc-terraform"
  description      = %q
  value_wo         = %q
  value_wo_version = %d
}
`, name, desc, value, version))
	}
	var setAt string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg(first, 1, "first"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_credential.c", "value_set", "true"),
					resource.TestCheckNoResourceAttr("testudo_credential.c", "value_wo"),
					resource.TestCheckResourceAttrWith("testudo_credential.c", "set_at", func(v string) error { setAt = v; return nil }),
					accCheckNoSecretsInState(first),
					accCheckNothingPending(t),
				),
			},
			{
				ResourceName:            "testudo_credential.c",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "value_wo_version"},
			},
			{
				// Without a new version only the description changes.
				Config: cfg(first, 1, "second"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_credential.c", "description", "second"),
					resource.TestCheckResourceAttrWith("testudo_credential.c", "set_at", func(v string) error {
						if v != setAt {
							return fmt.Errorf("the value was set again (set_at %s, was %s)", v, setAt)
						}
						return nil
					}),
				),
			},
			{
				// A new version sends the new value.
				Config: cfg(second, 2, "second"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith("testudo_credential.c", "set_at", func(v string) error {
						if v == setAt {
							return fmt.Errorf("set_at did not change: the value was not replaced")
						}
						return nil
					}),
					accCheckNoSecretsInState(first, second),
					accCheckNothingPending(t),
				),
			},
		},
	})
}
