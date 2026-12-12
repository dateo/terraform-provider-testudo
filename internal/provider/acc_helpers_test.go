// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Helpers for the acceptance tests: they run against the Testudo that
// scripts/testenv.sh starts, and reach it directly through the client to
// make changes behind Terraform's back and to check what is left.

// accClient returns a client for the test target.
func accClient(t *testing.T) *client.Client {
	t.Helper()
	insecure, _ := strconv.ParseBool(os.Getenv(envInsecure))
	c, err := client.New(client.Config{
		Endpoint: os.Getenv(envEndpoint),
		Token:    os.Getenv(envToken),
		Insecure: insecure,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// accName returns a name no earlier run used.
func accName(prefix string) string {
	return acctest.RandomWithPrefix("tfacc-" + prefix)
}

func accCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Minute)
}

// accKinds maps the resource types to their API path segments.
var accKinds = map[string]string{
	"testudo_zone":                  "zones",
	"testudo_alias":                 "aliases",
	"testudo_filter_rule":           "filter-rules",
	"testudo_nat_rule":              "nat-rules",
	"testudo_service":               "services",
	"testudo_service_group":         "service-groups",
	"testudo_host":                  "hosts",
	"testudo_host_group":            "host-groups",
	"testudo_geo_region":            "geo-regions",
	"testudo_firewall_policy":       "firewall-policies",
	"testudo_interface":             "interfaces",
	"testudo_vlan":                  "vlans",
	"testudo_bond":                  "bonds",
	"testudo_bridge":                "bridges",
	"testudo_route":                 "routes",
	"testudo_policy_route":          "policy-routes",
	"testudo_vrf":                   "vrfs",
	"testudo_gateway":               "gateways",
	"testudo_wg_tunnel":             "wg-tunnels",
	"testudo_wg_peer":               "wg-peers",
	"testudo_ipsec_tunnel":          "ipsec-tunnels",
	"testudo_credential":            "credentials",
	"testudo_dhcp_scope":            "dhcp-scopes",
	"testudo_dns_resolver":          "dns-resolvers",
	"testudo_dns_record":            "dns-records",
	"testudo_ntp_service":           "ntp-services",
	"testudo_router_advert":         "router-adverts",
	"testudo_role":                  "roles",
	"testudo_group":                 "groups",
	"testudo_user":                  "users",
	"testudo_access_resource":       "access-resources",
	"testudo_access_policy":         "access-policies",
	"testudo_bgp_neighbor":          "bgp-neighbors",
	"testudo_ospf_area":             "ospf-areas",
	"testudo_path_policy":           "path-policies",
	"testudo_dhcp_relay":            "dhcp-relays",
	"testudo_dhcpv6_client":         "dhcpv6-clients",
	"testudo_pppoe":                 "pppoe",
	"testudo_dynamic_dns":           "dynamic-dns",
	"testudo_xdp_filter":            "xdp-filters",
	"testudo_app_rule":              "app-rules",
	"testudo_lb_backend_pool":       "lb-backend-pools",
	"testudo_lb_router":             "lb-routers",
	"testudo_lb_service":            "lb-services",
	"testudo_middleware":            "middlewares",
	"testudo_certificate_authority": "certificate-authorities",
	"testudo_certificate":           "certificates",
	"testudo_wifi_radio":            "wifi-radios",
	"testudo_wifi_network":          "wifi-networks",
	"testudo_wifi_roaming_group":    "wifi-roaming-groups",
	"testudo_holiday_calendar":      "holiday-calendars",
	"testudo_mdm_connection":        "mdm-connections",
	"testudo_sign_in_settings":      "sign-in-settings",
	"testudo_snmp_profile":          "snmp-profiles",
	"testudo_network_device":        "network-devices",
	"testudo_infra_discovery":       "infra-discoveries",
}

// accCheckDestroyed checks that every testudo resource of the last state is
// gone from Testudo, and that nothing is left waiting for confirmation.
func accCheckDestroyed(t *testing.T) func(*terraform.State) error {
	return func(s *terraform.State) error {
		c := accClient(t)
		ctx, cancel := accCtx()
		defer cancel()
		for name, rs := range s.RootModule().Resources {
			seg, ok := accKinds[rs.Type]
			if !ok {
				continue
			}
			_, _, err := c.Objects(seg).Get(ctx, rs.Primary.ID)
			switch {
			case client.IsNotFound(err):
			case err != nil:
				return fmt.Errorf("%s: %w", name, err)
			default:
				return fmt.Errorf("%s (%s) still exists after destroy", name, rs.Primary.ID)
			}
		}
		return accCheckNothingPending(t)(s)
	}
}

// accCheckNothingPending checks GET /apply: no change waits for
// confirmation.
func accCheckNothingPending(t *testing.T) func(*terraform.State) error {
	return func(*terraform.State) error {
		ctx, cancel := accCtx()
		defer cancel()
		st, err := accClient(t).ApplyStatus(ctx)
		if err != nil {
			return err
		}
		if st.Pending != nil {
			return fmt.Errorf("change %d by %s is still pending", st.Pending.Index, st.Pending.Actor)
		}
		return nil
	}
}

// accCaptureID stores a resource's id from state into *id.
func accCaptureID(resourceName string, id *string) func(*terraform.State) error {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not in state", resourceName)
		}
		*id = rs.Primary.ID
		return nil
	}
}

// accEdit changes an object through the API, as someone in the console
// would, and confirms the change.
func accEdit(t *testing.T, seg, id string, change func(client.Object)) {
	t.Helper()
	c := accClient(t)
	ctx, cancel := accCtx()
	defer cancel()
	obj, v, err := c.Objects(seg).Get(ctx, id)
	if err != nil {
		t.Fatalf("reading %s/%s: %v", seg, id, err)
	}
	change(obj)
	if _, err := c.Write(ctx, client.Op{Type: client.OpUpdate, Kind: seg, ID: id, Object: obj, IfMatch: v}); err != nil {
		t.Fatalf("changing %s/%s: %v", seg, id, err)
	}
}

// accCreate creates an object through the API and returns its id.
func accCreate(t *testing.T, seg string, obj client.Object) string {
	t.Helper()
	ctx, cancel := accCtx()
	defer cancel()
	id := uuid.NewString()
	if _, err := accClient(t).Write(ctx, client.Op{Type: client.OpCreate, Kind: seg, ID: id, Object: obj}); err != nil {
		t.Fatalf("creating %s: %v", seg, err)
	}
	return id
}

// accDelete deletes an object through the API, if it is there.
func accDelete(t *testing.T, seg, id string) {
	t.Helper()
	c := accClient(t)
	ctx, cancel := accCtx()
	defer cancel()
	_, v, err := c.Objects(seg).Get(ctx, id)
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		t.Fatalf("reading %s/%s: %v", seg, id, err)
	}
	if _, err := c.Write(ctx, client.Op{Type: client.OpDelete, Kind: seg, ID: id, IfMatch: v}); err != nil && !client.IsNotFound(err) {
		t.Fatalf("deleting %s/%s: %v", seg, id, err)
	}
}

// accConfig is the provider block for acceptance tests (settings from the
// environment) followed by the resources.
func accConfig(parts ...string) string {
	return "provider \"testudo\" {}\n" + strings.Join(parts, "\n")
}

// accMayView skips a test when the target's token may not view every kind
// it names (whoami's may): for tests that only read.
func accMayView(t *testing.T, kinds ...string) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests run with %s=1", resource.EnvTfAcc)
	}
	testAccPreCheck(t)
	ctx, cancel := accCtx()
	defer cancel()
	id, err := accClient(t).Whoami(ctx)
	if err != nil {
		t.Fatalf("whoami: %v", err)
	}
	for _, k := range kinds {
		if !id.May[k].View {
			t.Skipf("the token may not view %s here", k)
		}
	}
}

// accNeeds skips a test when the target's token may not create and delete
// every kind it names (whoami's may). A lab token scoped to some areas
// runs the tests it can and skips the rest, with the reason.
func accNeeds(t *testing.T, kinds ...string) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests run with %s=1", resource.EnvTfAcc)
	}
	testAccPreCheck(t)
	ctx, cancel := accCtx()
	defer cancel()
	id, err := accClient(t).Whoami(ctx)
	if err != nil {
		t.Fatalf("whoami: %v", err)
	}
	for _, k := range kinds {
		if r := id.May[k]; !r.Create || !r.Delete {
			t.Skipf("the token may not create and delete %s here", k)
		}
	}
}
