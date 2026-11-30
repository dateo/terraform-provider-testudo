// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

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

// TestAccAccess: an access resource (SSH to a host) and a policy that lets
// a user ask for it, with approval.
func TestAccAccess(t *testing.T) {
	accNeeds(t, "access_resource", "access_policy", "user", "host")
	host, res, pol, user := accName("srv"), accName("ssh"), accName("pol"), accName("alice")
	cfg := func(port, duration string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_host" "srv" {
  name      = %[1]q
  addresses = ["198.51.100.90"]
}

resource "testudo_user" "alice" {
  name     = %[4]q
  username = %[4]q
  source   = "local"
}

resource "testudo_access_resource" "ssh" {
  name        = %[2]q
  type        = "network"
  protocol    = "tcp"
  ports       = %[6]q
  target_host = testudo_host.srv.id
  reach       = "direct"
}

resource "testudo_access_policy" "p" {
  name              = %[3]q
  resource          = testudo_access_resource.ssh.id
  users             = [testudo_user.alice.id]
  max_duration      = %[5]q
  requires_approval = true
}
`, host, res, pol, user, duration, port))
	}
	resource.Test(t, accLifecycle(t,
		cfg("22", "1h"),
		cfg("2222", "2h"),
		[]string{"testudo_access_resource.ssh", "testudo_access_policy.p"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("testudo_access_resource.ssh", "target_host", "testudo_host.srv", "id"),
			resource.TestCheckResourceAttrPair("testudo_access_policy.p", "resource", "testudo_access_resource.ssh", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_access_policy.p", "users.*", "testudo_user.alice", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_access_policy.p", "max_duration", "2h"),
			resource.TestCheckResourceAttr("testudo_access_resource.ssh", "ports", "2222"),
		),
	))
}
