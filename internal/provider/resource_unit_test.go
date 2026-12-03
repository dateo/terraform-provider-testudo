// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These tests run real Terraform against fakeAPI. They check the generic
// resource and data source code that every generated kind shares: create,
// read, update, import, delete, drift, and that no apply leaves a diff
// behind (the framework plans again after every step).

func fakeProviderBlock(url string) string {
	return fmt.Sprintf(`
provider "testudo" {
  endpoint = %q
  token    = "test"
  insecure = true
}
`, url)
}

func TestUnitZoneAndRuleLifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if n := api.count("zones") + api.count("filter-rules"); n != 0 {
				return fmt.Errorf("%d objects left after destroy", n)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				// Create: a zone and a rule that references it. Optional
				// attributes left out must not show a diff afterwards.
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "drop"
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
  enabled   = true
  labels    = { team = "net" }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("testudo_zone.lan", "id", regexp.MustCompile(`^[0-9a-f-]{36}$`)),
					resource.TestCheckResourceAttr("testudo_zone.lan", "scope", "global"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "version", "1"),
					resource.TestCheckNoResourceAttr("testudo_zone.lan", "intra_zone"),
					resource.TestCheckResourceAttrPair("testudo_filter_rule.allow", "from_zones.0", "testudo_zone.lan", "id"),
					resource.TestCheckResourceAttr("testudo_filter_rule.allow", "labels.team", "net"),
					func(*terraform.State) error {
						if api.pending != 0 {
							return fmt.Errorf("change %d left pending", api.pending)
						}
						return nil
					},
				),
			},
			{
				// Update in place, including setting a bool to false and
				// removing an optional attribute.
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "reject"
  description    = "inside"
  intra_zone     = false
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.lan", "default_action", "reject"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "intra_zone", "false"),
					resource.TestCheckResourceAttr("testudo_zone.lan", "version", "2"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.allow", "labels.%"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.allow", "enabled"),
				),
			},
			{
				// Import by id gives the same state.
				ResourceName:            "testudo_zone.lan",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "intra_zone"},
			},
			{
				// Drift: someone changes the zone in the console. Terraform
				// sees it and puts it back.
				PreConfig: func() {
					api.edit("zones", "lan", func(o map[string]any) { o["default_action"] = "accept" })
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: p + `
resource "testudo_zone" "lan" {
  name           = "lan"
  default_action = "reject"
  description    = "inside"
  intra_zone     = false
}

resource "testudo_filter_rule" "allow" {
  name      = "allow-lan"
  action    = "accept"
  protocol  = "tcp"
  from_zones = [testudo_zone.lan.id]
}

data "testudo_zone" "by_name" {
  name       = "lan"
  depends_on = [testudo_zone.lan]
}

data "testudo_filter_rules" "all" {
  depends_on = [testudo_filter_rule.allow]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_zone.lan", "default_action", "reject"),
					resource.TestCheckResourceAttrPair("data.testudo_zone.by_name", "id", "testudo_zone.lan", "id"),
					resource.TestCheckResourceAttr("data.testudo_zone.by_name", "anti_spoof", "false"),
					resource.TestCheckResourceAttr("data.testudo_filter_rules.all", "items.#", "1"),
					resource.TestCheckResourceAttr("data.testudo_filter_rules.all", "items.0.name", "allow-lan"),
				),
			},
		},
	})
}

func TestUnitDeleteRemovedOutsideTerraform(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)
	cfg := p + `
resource "testudo_alias" "a" {
  name = "a"
  type = "host"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				// A 404 on read removes the resource from state; the plan
				// creates it again.
				PreConfig: func() {
					api.mu.Lock()
					for id := range api.objects["aliases"] {
						delete(api.objects["aliases"], id)
					}
					api.mu.Unlock()
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestUnitConflictAndInUse(t *testing.T) {
	api, srv := newFakeAPI(t)
	p := fakeProviderBlock(srv.URL)
	base := p + `
resource "testudo_zone" "dmz" {
  name           = "dmz"
  default_action = "drop"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: base},
			{
				// A rule that references the zone.
				Config: base + `
resource "testudo_filter_rule" "r" {
  name       = "r"
  action     = "drop"
  protocol   = "any"
  to_zones   = [testudo_zone.dmz.id]
}
`,
			},
			{
				// Remove the zone from the configuration while the rule
				// still points at it (through a data source, so Terraform
				// cannot order the delete after the rule): in_use lists the
				// rule.
				Config: p + `
resource "testudo_filter_rule" "r" {
  name       = "r"
  action     = "drop"
  protocol   = "any"
  to_zones   = ["` + "${data.testudo_zone.dmz.id}" + `"]
}

data "testudo_zone" "dmz" {
  name = "dmz"
}
`,
				ExpectError: regexp.MustCompile(`(?s)still\s+in\s+use.*filter_rule\s+"r".*to_zones`),
			},
			{
				// Clean up: drop the reference so the zone can go.
				PreConfig: func() {
					api.edit("filter-rules", "r", func(o map[string]any) { delete(o, "to_zones") })
				},
				Config: p,
			},
		},
	})
}

func TestUnitInvalidFieldPointsAtAttribute(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderBlock(srv.URL) + `
resource "testudo_zone" "z" {
  name           = "invalid"
  default_action = "drop"
}
`,
			ExpectError: regexp.MustCompile(`(?s)with testudo_zone\.z,.*name.*is\s+not\s+allowed`),
		}},
	})
}

func TestUnitInvalidListElementPointsAtAttribute(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderBlock(srv.URL) + `
resource "testudo_alias" "bad" {
  name    = "bad"
  type    = "fqdn"
  entries = ["printer.example.org", "notaname"]
}
`,
			ExpectError: regexp.MustCompile(`(?s)invalid\s+value.*with\s+testudo_alias\.bad,.*notaname\s+is\s+not\s+valid:\s+expected\s+a\s+DNS\s+name`),
		}},
	})
}

// TestUnitMatchFields covers the Match lists: Testudo takes references and
// typed-in values and answers with objects ({"ref": ...}).
func TestUnitMatchFields(t *testing.T) {
	_, srv := newFakeAPI(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fakeProviderBlock(srv.URL) + `
resource "testudo_alias" "a" {
  name    = "a"
  type    = "identity"
  entries = ["alice"]
}

resource "testudo_filter_rule" "r" {
  name           = "r"
  action         = "accept"
  protocol       = "tcp"
  from_addresses = [{ ref = testudo_alias.a.id }]
  to_addresses   = [{ literal = "192.0.2.0/24" }, { literal = "192.0.2.7", negate = true }]
  services       = [{ literal = "8000-8100" }]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("testudo_filter_rule.r", "from_addresses.0.ref", "testudo_alias.a", "id"),
					resource.TestCheckNoResourceAttr("testudo_filter_rule.r", "from_addresses.0.literal"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "to_addresses.1.negate", "true"),
					resource.TestCheckResourceAttr("testudo_filter_rule.r", "services.0.literal", "8000-8100"),
				),
			},
			{
				ResourceName:            "testudo_filter_rule.r",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}

// accCheckNoSecretsInState fails when any attribute of any resource holds a
// secret value, the mask, or a secret field.
func accCheckNoSecretsInState(values ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			for k, v := range rs.Primary.Attributes {
				for _, n := range secretNames {
					if k == n || strings.HasPrefix(k, n+".") {
						return fmt.Errorf("%s: state has the secret field %s", name, k)
					}
				}
				if v == secretMask {
					return fmt.Errorf("%s: %s holds the secret mask", name, k)
				}
				for _, sv := range values {
					if sv != "" && strings.Contains(v, sv) {
						return fmt.Errorf("%s: %s holds a secret value", name, k)
					}
				}
			}
		}
		return nil
	}
}

// TestUnitWireGuardSecrets: a tunnel gets its key from wg/tunnel-key (the
// private key stays on the node), its public key reaches state, and its
// key_ref does not. Updates send the mask, so Testudo keeps the tunnel's
// key and a peer's preshared key set in the console.
func TestUnitWireGuardSecrets(t *testing.T) {
	api, srv := newFakeAPI(t)
	api.addNode("00000000-0000-4000-8000-000000000001")
	cfg := func(port int, keepalive int) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "testudo_zone" "vpn" {
  name           = "vpn"
  default_action = "drop"
}

resource "testudo_wg_tunnel" "t" {
  name        = "wg0"
  device      = "wg0"
  scope       = "node:00000000-0000-4000-8000-000000000001"
  mode        = "road_warrior"
  zone        = testudo_zone.vpn.id
  addresses   = ["10.99.0.1/24"]
  listen_port = %d
}

resource "testudo_wg_peer" "p" {
  name        = "laptop"
  tunnel      = testudo_wg_tunnel.t.id
  public_key  = "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="
  allowed_ips = ["10.99.0.10/32"]
  keepalive   = %d
}
`, port, keepalive)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(51820, 0),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_wg_tunnel.t", "public_key", fakeTunnelPublicKey),
					accCheckNoSecretsInState(fakeTunnelKeyRef),
					func(*terraform.State) error {
						if got := api.stored("wg-tunnels", "wg0")["key_ref"]; got != fakeTunnelKeyRef {
							return fmt.Errorf("the tunnel was created with key_ref %v", got)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "testudo_wg_tunnel.t",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				// Someone sets a preshared key for the peer in the console;
				// then both objects change in Terraform.
				PreConfig: func() {
					api.edit("wg-peers", "laptop", func(o map[string]any) { o["preshared_ref"] = "wg-psk-console" })
				},
				Config: cfg(51821, 25),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_wg_tunnel.t", "listen_port", "51821"),
					resource.TestCheckResourceAttr("testudo_wg_tunnel.t", "public_key", fakeTunnelPublicKey),
					accCheckNoSecretsInState(fakeTunnelKeyRef, "wg-psk-console"),
					func(*terraform.State) error {
						if got := api.stored("wg-tunnels", "wg0")["key_ref"]; got != fakeTunnelKeyRef {
							return fmt.Errorf("the update lost the tunnel's key: key_ref is %v", got)
						}
						if got := api.stored("wg-peers", "laptop")["preshared_ref"]; got != "wg-psk-console" {
							return fmt.Errorf("the update lost the peer's preshared key: preshared_ref is %v", got)
						}
						return nil
					},
				),
			},
		},
	})
}

// TestUnitCredentialValue: a credential's value is write-only. It goes into
// the create body, never into state; an update without a new version leaves
// it alone, and a new version sends it by PUT .../value (a confirmed
// change of its own), since Testudo refuses it in an update body.
func TestUnitCredentialValue(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(desc, value string, version int) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "testudo_credential" "psk" {
  name             = "branch-psk"
  type             = "psk"
  description      = %q
  value_wo         = %q
  value_wo_version = %d
}
`, desc, value, version)
	}
	id := func() string {
		api.mu.Lock()
		defer api.mu.Unlock()
		for id := range api.objects["credentials"] {
			return id
		}
		return ""
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("first", "s3cret-one", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_credential.psk", "value_set", "true"),
					resource.TestCheckResourceAttr("testudo_credential.psk", "value_wo_version", "1"),
					resource.TestCheckNoResourceAttr("testudo_credential.psk", "value_wo"),
					accCheckNoSecretsInState("s3cret-one"),
					func(*terraform.State) error {
						if got := api.secrets[id()]; got != "s3cret-one" {
							return fmt.Errorf("secret store holds %q", got)
						}
						return nil
					},
				),
			},
			{
				// Only the description changes: no PUT of the value.
				Config: cfg("second", "s3cret-one", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_credential.psk", "description", "second"),
					func(*terraform.State) error {
						if n := api.writes["PUT value"]; n != 0 {
							return fmt.Errorf("the value was sent %d times without a new version", n)
						}
						return nil
					},
				),
			},
			{
				// A new version sends the new value.
				Config: cfg("second", "s3cret-two", 2),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_credential.psk", "value_wo_version", "2"),
					resource.TestCheckResourceAttrSet("testudo_credential.psk", "set_at"),
					accCheckNoSecretsInState("s3cret-one", "s3cret-two"),
					func(*terraform.State) error {
						if api.writes["PUT value"] != 1 || api.secrets[id()] != "s3cret-two" {
							return fmt.Errorf("PUT value %d times, secret store holds %q", api.writes["PUT value"], api.secrets[id()])
						}
						if api.pending != 0 {
							return fmt.Errorf("change %d left pending", api.pending)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "testudo_credential.psk",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "value_wo_version"},
			},
		},
	})
}

// TestUnitUserPassword: a local user's password is write-only and goes by
// POST /users/{id}/password right after the create (the create body does
// not take it), and again only when password_wo_version changes.
func TestUnitUserPassword(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(pw string, version int, disabled bool) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "testudo_user" "u" {
  name                = "bob"
  username            = "bob"
  source              = "local"
  disabled            = %t
  password_wo         = %q
  password_wo_version = %d
}
`, disabled, pw, version)
	}
	id := func() string {
		api.mu.Lock()
		defer api.mu.Unlock()
		for id := range api.objects["users"] {
			return id
		}
		return ""
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("first-Passw0rd", 1, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					accCheckNoSecretsInState("first-Passw0rd"),
					func(*terraform.State) error {
						if api.writes["POST password"] != 1 || api.secrets[id()] != "first-Passw0rd" {
							return fmt.Errorf("password set %d times, store holds %q", api.writes["POST password"], api.secrets[id()])
						}
						return nil
					},
				),
			},
			{
				Config: cfg("first-Passw0rd", 1, true),
				Check: func(*terraform.State) error {
					if api.writes["POST password"] != 1 {
						return fmt.Errorf("the password was sent again without a new version")
					}
					return nil
				},
			},
			{
				Config: cfg("second-Passw0rd", 2, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					accCheckNoSecretsInState("first-Passw0rd", "second-Passw0rd"),
					func(*terraform.State) error {
						if api.writes["POST password"] != 2 || api.secrets[id()] != "second-Passw0rd" {
							return fmt.Errorf("password set %d times, store holds %q", api.writes["POST password"], api.secrets[id()])
						}
						return nil
					},
				),
			},
		},
	})
}

// TestUnitCertificate: an internal_ca certificate gets its key and chain
// from pki/issue; an imported one sends its chain and write-only key to
// pki/import, keeps its configured domains, and never has the key in
// state; changing the domains replaces the certificate.
func TestUnitCertificate(t *testing.T) {
	api, srv := newFakeAPI(t)
	key := "-----BEGIN PRIVATE KEY-----\nc2VjcmV0LWtleQ==\n-----END PRIVATE KEY-----\n"
	chain := "-----BEGIN CERTIFICATE-----\naW1wb3J0ZWQ=\n-----END CERTIFICATE-----\n"
	cfg := func(internalDomain string) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "testudo_certificate" "internal" {
  name    = "intranet"
  source  = "internal_ca"
  domains = [%q]
}

resource "testudo_certificate" "imported" {
  name       = "shop"
  source     = "import"
  domains    = ["shop.example.org"]
  chain_pem  = %q
  key_pem_wo = %q
}
`, internalDomain, chain, key)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("intranet.example.org"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_certificate.internal", "chain_pem", fakeIssuedChain),
					resource.TestCheckResourceAttrSet("testudo_certificate.internal", "not_after"),
					resource.TestCheckResourceAttr("testudo_certificate.imported", "domains.0", "shop.example.org"),
					resource.TestCheckNoResourceAttr("testudo_certificate.imported", "key_pem_wo"),
					accCheckNoSecretsInState(key, "pki-key-1", "pki-key-2"),
					func(*terraform.State) error {
						for _, v := range api.secrets {
							if v == key {
								return nil
							}
						}
						return fmt.Errorf("the private key did not reach pki/import")
					},
				),
			},
			{
				// New names: an issued certificate covers fixed names, so it
				// is replaced.
				Config: cfg("intranet2.example.org"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("testudo_certificate.internal", plancheck.ResourceActionReplace),
						plancheck.ExpectResourceAction("testudo_certificate.imported", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.TestCheckResourceAttr("testudo_certificate.internal", "domains.0", "intranet2.example.org"),
			},
		},
	})
}

// TestUnitOIDCClientSecret: the client secret goes to oidc/client-secret,
// the provider object gets only the entry's name, an update without a new
// version keeps the entry (the mask), and a new version stores a new
// secret and points the provider at it. No secret reaches state.
func TestUnitOIDCClientSecret(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(secret string, version int, claim string) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "testudo_oidc_provider" "idp" {
  name              = "corp"
  issuer            = "https://idp.example.org"
  client_id         = "testudo"
  redirect_url      = "https://fw.example.org/oidc/callback"
  username_claim    = %q
  secret_wo         = %q
  secret_wo_version = %d
}
`, claim, secret, version)
	}
	ref := func() any {
		api.mu.Lock()
		defer api.mu.Unlock()
		for _, o := range api.objects["oidc-providers"] {
			return o["client_secret_ref"]
		}
		return nil
	}
	expect := func(want, secret string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := ref(); got != want || api.secrets[want] != secret {
				return fmt.Errorf("client_secret_ref %v (want %s), store holds %q", got, want, api.secrets[want])
			}
			return nil
		}
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("first-client-secret", 1, "preferred_username"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("testudo_oidc_provider.idp", "secret_wo"),
					accCheckNoSecretsInState("first-client-secret", "oidc-1"),
					expect("oidc-1", "first-client-secret"),
				),
			},
			{
				// Without a new version the entry stays.
				Config: cfg("first-client-secret", 1, "email"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_oidc_provider.idp", "username_claim", "email"),
					expect("oidc-1", "first-client-secret"),
				),
			},
			{
				Config: cfg("second-client-secret", 2, "email"),
				Check: resource.ComposeAggregateTestCheckFunc(
					accCheckNoSecretsInState("first-client-secret", "second-client-secret", "oidc-1", "oidc-2"),
					expect("oidc-2", "second-client-secret"),
				),
			},
		},
	})
}
