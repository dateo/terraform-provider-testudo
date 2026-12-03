// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

func diagsText(d diag.Diagnostics) string {
	var b strings.Builder
	for _, x := range d {
		b.WriteString(x.Summary() + " | " + x.Detail() + "\n")
	}
	return b.String()
}

func TestConflictNamesChangedFields(t *testing.T) {
	t.Parallel()
	err := &client.Problem{Status: 409, Code: "conflict", CurrentVersion: 5, Diff: []client.FieldDiff{
		{Field: "name", Yours: "lan", Current: "lan-2"},
		{Field: "interfaces", Yours: []any{"eth1"}, Current: []any{"eth1", "eth2"}},
	}}
	got := diagsText(apiDiagnostics("update", `testudo_zone "lan"`, err, nil))
	for _, s := range []string{
		`Could not update testudo_zone "lan": it was changed outside Terraform`,
		"version 5",
		`- name: Terraform has "lan", Testudo has "lan-2"`,
		`- interfaces: Terraform has ["eth1"], Testudo has ["eth1","eth2"]`,
		"terraform refresh",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("missing %q in\n%s", s, got)
		}
	}
}

func TestInUseListsReferences(t *testing.T) {
	t.Parallel()
	err := &client.Problem{Status: 409, Code: "in_use", UsedBy: []client.Use{{Kind: "filter_rule", ID: "r1", Name: "allow-web", Field: "to_zones"}}}
	got := diagsText(apiDiagnostics("delete", `testudo_zone "dmz"`, err, nil))
	if !strings.Contains(got, "it is still in use") || !strings.Contains(got, `filter_rule "allow-web" (id r1) in to_zones`) {
		t.Errorf("diagnostics:\n%s", got)
	}
}

func TestInvalidFieldsGetAttributePaths(t *testing.T) {
	t.Parallel()
	err := &client.Problem{Status: 422, Code: "invalid", Fields: []client.FieldError{
		{Field: "name", Rule: "required", Message: "is required"},
		{Field: "other", Rule: "x", Message: "bad", Value: "7"},
	}}
	d := apiDiagnostics("create", "testudo_zone", err, func(f string) (path.Path, bool) {
		return path.Root(f), f == "name"
	})
	if len(d) != 2 {
		t.Fatalf("diagnostics: %s", diagsText(d))
	}
	if wp, ok := d[0].(diag.DiagnosticWithPath); !ok || !wp.Path().Equal(path.Root("name")) {
		t.Errorf("first diagnostic has no attribute path: %#v", d[0])
	}
	if !strings.Contains(d[1].Detail(), `other: bad (value "7")`) {
		t.Errorf("second: %s", d[1].Detail())
	}
}

func TestWriteErrorsKeepTheirMessage(t *testing.T) {
	t.Parallel()
	locked := &client.LockedError{Pending: &client.Pending{Index: 3, Actor: "alice", Deadline: time.Now()}, Waited: time.Minute}
	stage := &client.StageError{Op: client.Op{Type: client.OpCreate, Kind: "zones"}, Problem: &client.Problem{Status: 502, Code: "stage_failed", Stage: "nftables", Phase: "apply", RolledBack: true}}
	confirm := &client.ConfirmError{Op: client.Op{Type: client.OpCreate, Kind: "zones"}, Index: 4, Err: errors.New("boom"), RolledBack: true}
	for want, err := range map[string]error{
		"another change is waiting for confirmation": locked,
		"a stage refused the change":                 stage,
		"the change was not confirmed":               confirm,
	} {
		got := diagsText(apiDiagnostics("create", "testudo_zone", err, nil))
		if !strings.Contains(got, want) || !strings.Contains(got, err.Error()) {
			t.Errorf("%T:\n%s", err, got)
		}
	}
}
