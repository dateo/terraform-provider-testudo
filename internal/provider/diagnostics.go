// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// apiDiagnostics turns an error from the client into diagnostics a user
// can act on. what names the object, such as `testudo_zone "lan"`.
// fieldPath maps an API field name (from a 422) to the attribute path;
// when it returns false the error is reported without a path.
func apiDiagnostics(action, what string, err error, fieldPath func(string) (path.Path, bool)) diag.Diagnostics {
	var diags diag.Diagnostics
	summary := fmt.Sprintf("Could not %s %s", action, what)

	var (
		locked  *client.LockedError
		stage   *client.StageError
		confirm *client.ConfirmError
	)
	switch {
	case errors.As(err, &locked):
		diags.AddError(summary+": another change is waiting for confirmation", locked.Error())
		return diags
	case errors.As(err, &stage):
		diags.AddError(summary+": a stage refused the change", stage.Error())
		return diags
	case errors.As(err, &confirm):
		diags.AddError(summary+": the change was not confirmed", confirm.Error())
		return diags
	}

	p, ok := client.AsProblem(err)
	if !ok {
		diags.AddError(summary, err.Error())
		return diags
	}
	switch {
	case client.IsConflict(err):
		diags.AddError(summary+": it was changed outside Terraform", conflictDetail(p))
	case client.IsInUse(err):
		diags.AddError(summary+": it is still in use", inUseDetail(p))
	case p.Code == "invalid" && len(p.Fields) > 0:
		for _, f := range p.Fields {
			msg := f.Message
			if f.Value != "" {
				msg += fmt.Sprintf(" (value %q)", f.Value)
			}
			if fieldPath != nil {
				if ap, ok := fieldPath(f.Field); ok {
					diags.AddAttributeError(ap, summary+": invalid value", msg)
					continue
				}
			}
			diags.AddError(summary+": invalid value", fmt.Sprintf("%s: %s", f.Field, msg))
		}
	case p.Code == "inconsistent":
		var b strings.Builder
		b.WriteString(p.Message)
		for _, x := range p.Problems {
			fmt.Fprintf(&b, "\n- %s %q", x.Kind, x.Name)
			if x.Field != "" {
				fmt.Fprintf(&b, " (%s)", x.Field)
			}
			fmt.Fprintf(&b, ": %s", x.Message)
		}
		diags.AddError(summary+": the model would become inconsistent", b.String())
	case client.IsUnauthorized(err):
		diags.AddError(summary+": the API token was refused", err.Error())
	case client.IsForbidden(err):
		diags.AddError(summary+": the API token lacks a permission", err.Error())
	default:
		diags.AddError(summary, err.Error())
	}
	return diags
}

func conflictDetail(p *client.Problem) string {
	var b strings.Builder
	b.WriteString("The object changed in Testudo since Terraform last read it")
	if p.CurrentVersion > 0 {
		fmt.Fprintf(&b, " (it is at version %d now)", p.CurrentVersion)
	}
	b.WriteString(".")
	if len(p.Diff) > 0 {
		b.WriteString(" Changed fields:")
		for _, d := range p.Diff {
			fmt.Fprintf(&b, "\n- %s: Terraform has %s, Testudo has %s", d.Field, jsonValue(d.Yours), jsonValue(d.Current))
		}
	}
	b.WriteString("\n\nRun terraform refresh (or terraform apply -refresh-only) to read the current object, then plan again.")
	return b.String()
}

func inUseDetail(p *client.Problem) string {
	if len(p.UsedBy) == 0 {
		return p.Message
	}
	var b strings.Builder
	b.WriteString("Other objects still reference it:")
	for _, u := range p.UsedBy {
		fmt.Fprintf(&b, "\n- %s %q (id %s) in %s", u.Kind, u.Name, u.ID, u.Field)
	}
	b.WriteString("\n\nRemove those references first. When they are managed by Terraform too, a reference in the configuration lets Terraform order the changes.")
	return b.String()
}

func jsonValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
