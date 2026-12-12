// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 5 of #9: identity and access (role, group,
// user, access_resource, access_policy). api_token is not a resource: a
// token may not create or change tokens. The tests skip on a token that
// may not create these kinds (accNeeds), such as a lab token scoped to the
// firewall.

// TestAccIdentity: a role, a group with the role, and a local user in the
// group with a password. The password is write-only.
func TestAccIdentity(t *testing.T) {
	accNeeds(t, "role", "group", "user")
	role, group, user := accName("role"), accName("group"), accName("user")
	pw := "Tfacc-" + accName("pw")
	// disabled is only set in the update: a configured false would be null
	// after an import (Testudo leaves zero values out).
	cfg := func(perms, disabled string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_role" "r" {
  name        = %[1]q
  description = "read the firewall"
  permissions = %[4]s
}

resource "testudo_group" "g" {
  name        = %[2]q
  description = %[7]q
  roles       = [testudo_role.r.id]
}

resource "testudo_user" "u" {
  name                = %[3]q
  username            = %[3]q
  source              = "local"
  groups              = [testudo_group.g.id]
  %[5]s
  password_wo         = %[6]q
  password_wo_version = 1
}
`, role, group, user, perms, disabled, pw, perms+" readers"))
	}
	tc := accLifecycle(t,
		cfg(`["firewall:read"]`, ""),
		cfg(`["firewall:read", "objects:read"]`, "disabled = true"),
		[]string{"testudo_role.r", "testudo_group.g"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_role.r", "permissions.#", "1"),
			resource.TestCheckTypeSetElemAttrPair("testudo_group.g", "roles.*", "testudo_role.r", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_user.u", "groups.*", "testudo_group.g", "id"),
			accCheckNoSecretsInState(pw),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_role.r", "permissions.1", "objects:read"),
			resource.TestCheckResourceAttr("testudo_user.u", "disabled", "true"),
			accCheckNoSecretsInState(pw),
		),
	)
	// The user is imported too; its password version is Terraform's own.
	tc.Steps = append(tc.Steps[:1], append([]resource.TestStep{{
		ResourceName: "testudo_user.u", ImportState: true, ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{"timeouts", "password_wo_version"},
	}}, tc.Steps[1:]...)...)
	resource.Test(t, tc)
}

// TestAccAccess: an access resource (SSH to an address) and a policy that
// lets a user ask for it, with approval.
func TestAccAccess(t *testing.T) {
	accNeeds(t, "access_resource", "access_policy", "user")
	res, pol, user := accName("ssh"), accName("pol"), accName("alice")
	cfg := func(port, duration string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_user" "alice" {
  name     = %[4]q
  username = %[4]q
  source   = "local"
}

# Reached directly, the resource names its target address; a target host
# would be reached by a virtual address (reach = "virtual").
resource "testudo_access_resource" "ssh" {
  name     = %[2]q
  type     = "network"
  protocol = "tcp"
  ports    = %[6]q
  target   = "198.51.100.90"
  reach    = "direct"
}

resource "testudo_access_policy" "p" {
  name     = %[3]q
  resource = testudo_access_resource.ssh.id
  steps = [
    { type = "who", users = [testudo_user.alice.id] },
    { type = "approval" },
    { type = "grant", max_duration = %[5]q },
  ]
}
`, "", res, pol, user, duration, port))
	}
	resource.Test(t, accLifecycle(t,
		cfg("22", "1h"),
		cfg("2222", "2h"),
		[]string{"testudo_access_resource.ssh", "testudo_access_policy.p"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_access_resource.ssh", "target", "198.51.100.90"),
			resource.TestCheckResourceAttrPair("testudo_access_policy.p", "resource", "testudo_access_resource.ssh", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_access_policy.p", "steps.0.users.*", "testudo_user.alice", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_access_policy.p", "steps.2.max_duration", "2h"),
			resource.TestCheckResourceAttr("testudo_access_resource.ssh", "ports", "2222"),
		),
	))
}

// TestAccRemoteGateway: an external remote gateway (a Guacamole with its
// API password as a credential), a managed one, and an SSH resource whose
// sessions go through the external one with a connection template. The
// managed gateway leaves enabled unset, so it stays disabled (false is
// the zero value, and an imported zero value reads as null): enabled, the
// node would have to run guacd, which the test image does not carry.
func TestAccRemoteGateway(t *testing.T) {
	accNeeds(t, "remote_gateway", "access_resource", "credential")
	ext, mgd, res := accName("guac"), accName("guacd"), accName("jump")
	cfg := func(retention int, template, url string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_credential" "api" {
  name             = "%[1]s-api"
  type             = "password"
  value_wo         = "tfacc-guacamole-api"
  value_wo_version = 1
}

resource "testudo_remote_gateway" "ext" {
  name           = %[1]q
  mode           = "external"
  url            = %[6]q
  api_user       = "testudo"
  api_credential = testudo_credential.api.id
}

resource "testudo_remote_gateway" "mgd" {
  name           = %[2]q
  mode           = "managed"
  recording      = true
  retention_days = %[4]d
}

resource "testudo_access_resource" "jump" {
  name     = %[3]q
  type     = "ssh"
  protocol = "tcp"
  ports    = "22"
  target   = "198.51.100.91"
  reach    = "direct"
  login    = "ops"
  gateway  = testudo_remote_gateway.ext.id
  template = %[5]q
}
`, ext, mgd, res, retention, template, url))
	}
	resource.Test(t, accLifecycle(t,
		cfg(30, "12", "https://guac.example.org/guacamole"),
		cfg(7, "13", "https://guac2.example.org/guacamole"),
		[]string{"testudo_remote_gateway.ext", "testudo_remote_gateway.mgd", "testudo_access_resource.jump"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_remote_gateway.ext", "mode", "external"),
			resource.TestCheckResourceAttrPair("testudo_remote_gateway.ext", "api_credential", "testudo_credential.api", "id"),
			resource.TestCheckResourceAttr("testudo_remote_gateway.mgd", "retention_days", "30"),
			resource.TestCheckResourceAttrPair("testudo_access_resource.jump", "gateway", "testudo_remote_gateway.ext", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_remote_gateway.mgd", "retention_days", "7"),
			resource.TestCheckResourceAttr("testudo_access_resource.jump", "template", "13"),
			resource.TestCheckResourceAttr("testudo_remote_gateway.ext", "url", "https://guac2.example.org/guacamole"),
		),
	))
}
