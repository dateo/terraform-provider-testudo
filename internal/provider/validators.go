// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// conditionKind is one of the schema's x-required-if, x-required-with,
// x-required-without and x-excluded-with rules.
type conditionKind int

const (
	// requiredIf: target is required when other has one of values.
	requiredIf conditionKind = iota + 1
	// requiredWith: target is required when other is set.
	requiredWith
	// requiredWithout: target is required when other is not set.
	requiredWithout
	// excludedWith: target must not be set when other is.
	excludedWith
)

// condition is a config validator for one conditional rule. other is the
// name of target's sibling attribute; under a list of objects the rule is
// checked for every element.
type condition struct {
	kind   conditionKind
	target path.Expression
	other  string
	values []string
}

var _ resource.ConfigValidator = condition{}

func (c condition) Description(context.Context) string {
	t, o := c.target.String(), c.other
	switch c.kind {
	case requiredIf:
		return fmt.Sprintf("%s is required when %s is %s", t, o, strings.Join(c.values, " or "))
	case requiredWith:
		return fmt.Sprintf("%s is required when %s is set", t, o)
	case requiredWithout:
		return fmt.Sprintf("%s is required when %s is not set", t, o)
	default:
		return fmt.Sprintf("%s cannot be set together with %s", t, o)
	}
}

func (c condition) MarkdownDescription(ctx context.Context) string { return c.Description(ctx) }

func (c condition) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	targets, diags := req.Config.PathMatches(ctx, c.target)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	for _, tp := range targets {
		// other lives next to target, under the same parent.
		op := tp.ParentPath().AtName(c.other)
		var target, other attr.Value
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, tp, &target)...)
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, op, &other)...)
		if resp.Diagnostics.HasError() {
			return
		}
		// Wait for values that are only known at apply.
		if target.IsUnknown() || other.IsUnknown() {
			continue
		}
		targetSet, otherSet := isSet(target), isSet(other)
		var fail bool
		switch c.kind {
		case requiredIf:
			s, ok := other.(types.String)
			fail = ok && !s.IsNull() && slices.Contains(c.values, s.ValueString()) && !targetSet
		case requiredWith:
			fail = otherSet && !targetSet
		case requiredWithout:
			fail = !otherSet && !targetSet
		case excludedWith:
			fail = otherSet && targetSet
		}
		if fail {
			resp.Diagnostics.AddAttributeError(tp, "Invalid attribute combination", c.describe(tp, op))
		}
	}
}

func (c condition) describe(tp, op path.Path) string {
	switch c.kind {
	case requiredIf:
		return fmt.Sprintf("%s is required when %s is %s.", tp, op, quoteJoin(c.values))
	case requiredWith:
		return fmt.Sprintf("%s is required when %s is set.", tp, op)
	case requiredWithout:
		return fmt.Sprintf("Set %s or %s.", tp, op)
	default:
		return fmt.Sprintf("%s cannot be set together with %s.", tp, op)
	}
}

func quoteJoin(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, " or ")
}

// isSet reports whether a configured value says something: not null, and
// not an empty string, list, set or map.
func isSet(v attr.Value) bool {
	if v == nil || v.IsNull() {
		return false
	}
	switch x := v.(type) {
	case types.String:
		return x.ValueString() != ""
	case types.List:
		return len(x.Elements()) > 0
	case types.Set:
		return len(x.Elements()) > 0
	case types.Map:
		return len(x.Elements()) > 0
	}
	return true
}
