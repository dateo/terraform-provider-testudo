// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// TestAccProviderConfigure proves the test target: it configures the
// provider from TESTUDO_ENDPOINT, TESTUDO_TOKEN and TESTUDO_INSECURE (see
// scripts/testenv.sh), which calls /whoami with the token. It runs only
// with TF_ACC=1.
func TestAccProviderConfigure(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_0_0),
		},
		Steps: []resource.TestStep{
			{
				Config: `provider "testudo" {}`,
			},
		},
	})
}
