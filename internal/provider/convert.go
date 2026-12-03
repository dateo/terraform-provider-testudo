// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// secretMask is what Testudo sends instead of a secret, and keeps the stored
// secret when it gets it back on an update.
const secretMask = "********"

// tfType returns the tftypes type of an attribute.
func (a *attrSpec) tfType() tftypes.Type {
	switch a.Type {
	case tString, tJSON:
		return tftypes.String
	case tInt64, tFloat64:
		return tftypes.Number
	case tBool:
		return tftypes.Bool
	case tList:
		return tftypes.List{ElementType: primitiveType(a.Elem)}
	case tSet:
		return tftypes.Set{ElementType: primitiveType(a.Elem)}
	case tMap:
		return tftypes.Map{ElementType: primitiveType(a.Elem)}
	case tObject:
		return objectType(a.Attrs)
	case tListObject:
		return tftypes.List{ElementType: objectType(a.Attrs)}
	}
	panic(fmt.Sprintf("attribute %s: unknown type %d", a.Name, a.Type))
}

func primitiveType(t valueType) tftypes.Type {
	return (&attrSpec{Type: t}).tfType()
}

func objectType(attrs []*attrSpec) tftypes.Object {
	types := make(map[string]tftypes.Type, len(attrs))
	for _, a := range attrs {
		types[a.Name] = a.tfType()
	}
	return tftypes.Object{AttributeTypes: types}
}

// ---------------------------------------------------------------------
// Terraform -> API

// apiInput is what toAPI reads.
type apiInput struct {
	// plan holds the values to send; config holds write-only values,
	// which never reach the plan.
	plan, config tftypes.Value
	// state is the prior state on update, null on create.
	state tftypes.Value
}

// toAPI builds the request body from the plan. Null attributes are left
// out, so the server applies its own zero value.
func toAPI(attrs []*attrSpec, in apiInput) (map[string]any, error) {
	plan, err := objectAttrs(in.plan)
	if err != nil {
		return nil, err
	}
	config, _ := objectAttrs(in.config)
	state, _ := objectAttrs(in.state)
	update := len(state) > 0

	out := map[string]any{}
	for _, a := range attrs {
		if !a.sent() {
			continue
		}
		if a.KeysOnly {
			continue // only in a pre-create call
		}
		if a.WriteOnly && a.SetPath != "" && (update || a.SetOnCreate) {
			// Not part of the object: valuesToSet sends it by SetPath.
			continue
		}
		if a.WriteOnly {
			v, ok, err := writeOnlyValue(a, config, plan, state, update)
			if err != nil {
				return nil, err
			}
			if ok {
				out[a.JSON] = v
			}
			continue
		}
		v, ok := plan[a.Name]
		if !ok || v.IsNull() || !v.IsKnown() {
			continue
		}
		var cfgChild, stateChild tftypes.Value
		if c, ok := config[a.Name]; ok {
			cfgChild = c
		}
		if s, ok := state[a.Name]; ok {
			stateChild = s
		}
		x, err := valueToAPI(a, v, cfgChild, stateChild)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.Name, err)
		}
		out[a.JSON] = x
	}
	return out, nil
}

// writeOnlyValue decides what to send for a secret. On create, the
// configured value. On update, the configured value when <field>_wo_version
// changed, and otherwise the mask, which tells Testudo to keep the stored
// secret.
func writeOnlyValue(a *attrSpec, config, plan, state map[string]tftypes.Value, update bool) (any, bool, error) {
	cv, ok := config[a.Name]
	set := ok && cv.IsKnown() && !cv.IsNull()
	if !update {
		if !set {
			return nil, false, nil
		}
		var s string
		if err := cv.As(&s); err != nil {
			return nil, false, err
		}
		return s, true, nil
	}
	changed := a.VersionAttr != "" && !plan[a.VersionAttr].Equal(state[a.VersionAttr])
	if !changed {
		return secretMask, true, nil
	}
	if !set {
		// The version moved and the value is gone: clear the secret.
		return "", true, nil
	}
	var s string
	if err := cv.As(&s); err != nil {
		return nil, false, err
	}
	return s, true, nil
}

func valueToAPI(a *attrSpec, v, config, state tftypes.Value) (any, error) {
	switch a.Type {
	case tString, tInt64, tFloat64, tBool:
		return primitiveToAPI(a.Type, v)
	case tJSON:
		var s string
		if err := v.As(&s); err != nil {
			return nil, err
		}
		var x any
		if err := json.Unmarshal([]byte(s), &x); err != nil {
			return nil, fmt.Errorf("not valid JSON: %w", err)
		}
		return x, nil
	case tList, tSet:
		var elems []tftypes.Value
		if err := v.As(&elems); err != nil {
			return nil, err
		}
		out := make([]any, 0, len(elems))
		for _, e := range elems {
			x, err := primitiveToAPI(a.Elem, e)
			if err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, nil
	case tMap:
		var elems map[string]tftypes.Value
		if err := v.As(&elems); err != nil {
			return nil, err
		}
		out := make(map[string]any, len(elems))
		for k, e := range elems {
			x, err := primitiveToAPI(a.Elem, e)
			if err != nil {
				return nil, err
			}
			out[k] = x
		}
		return out, nil
	case tObject:
		return toAPI(a.Attrs, apiInput{plan: v, config: config, state: state})
	case tListObject:
		var elems, cfgElems, stElems []tftypes.Value
		if err := v.As(&elems); err != nil {
			return nil, err
		}
		_ = config.As(&cfgElems)
		_ = state.As(&stElems)
		out := make([]any, 0, len(elems))
		for i, e := range elems {
			var c, s tftypes.Value
			if i < len(cfgElems) {
				c = cfgElems[i]
			}
			if i < len(stElems) {
				s = stElems[i]
			}
			x, err := toAPI(a.Attrs, apiInput{plan: e, config: c, state: s})
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			out = append(out, x)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown type %d", a.Type)
}

func primitiveToAPI(t valueType, v tftypes.Value) (any, error) {
	switch t {
	case tString:
		var s string
		err := v.As(&s)
		return s, err
	case tBool:
		var b bool
		err := v.As(&b)
		return b, err
	case tInt64:
		var n big.Float
		if err := v.As(&n); err != nil {
			return nil, err
		}
		i, acc := n.Int64()
		if acc != big.Exact {
			return nil, fmt.Errorf("%s is not a whole number", n.String())
		}
		return i, nil
	case tFloat64:
		var n big.Float
		if err := v.As(&n); err != nil {
			return nil, err
		}
		f, _ := n.Float64()
		return f, nil
	}
	return nil, fmt.Errorf("unknown type %d", t)
}

func objectAttrs(v tftypes.Value) (map[string]tftypes.Value, error) {
	if v.Type() == nil || v.IsNull() || !v.IsKnown() {
		return nil, nil
	}
	var m map[string]tftypes.Value
	if err := v.As(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// ---------------------------------------------------------------------
// API -> Terraform

// fromAPIOptions says how fromAPI fills attributes the API leaves at their
// zero value.
type fromAPIOptions struct {
	// keepZero sets zero values as they come (data sources). Without it,
	// a zero value stays null where the prior value was null, so that an
	// attribute left out of the configuration does not show a diff.
	keepZero bool
}

// fromAPI builds an object value from an API object. prior is the plan
// (after create and update) or the state (on read); it decides whether a
// zero value is null, and keeps the configured spelling of values the
// server sends back in another form.
func fromAPI(attrs []*attrSpec, obj map[string]any, prior tftypes.Value, opts fromAPIOptions) (tftypes.Value, error) {
	priors, _ := objectAttrs(prior)
	vals := make(map[string]tftypes.Value, len(attrs))
	for _, a := range attrs {
		p, ok := priors[a.Name]
		if !ok {
			p = tftypes.NewValue(a.tfType(), nil)
		}
		switch {
		case a.WriteOnly:
			// Never in state.
			vals[a.Name] = tftypes.NewValue(a.tfType(), nil)
			continue
		case a.WOVersion:
			// Only Terraform knows it; carry it over.
			if !p.IsKnown() {
				p = tftypes.NewValue(a.tfType(), nil)
			}
			vals[a.Name] = p
			continue
		}
		v, err := attrFromAPI(a, obj[a.JSON], p, opts)
		if err != nil {
			return tftypes.Value{}, fmt.Errorf("%s: %w", a.Name, err)
		}
		vals[a.Name] = v
	}
	return tftypes.NewValue(objectType(attrs), vals), nil
}

func attrFromAPI(a *attrSpec, x any, prior tftypes.Value, opts fromAPIOptions) (tftypes.Value, error) {
	typ := a.tfType()
	priorNull := prior.IsNull() || !prior.IsKnown()
	if isZero(x) && !opts.keepZero && !a.ReadOnly && !a.Computed && priorNull {
		return tftypes.NewValue(typ, nil), nil
	}
	if x == nil {
		switch {
		case opts.keepZero && a.Type != tObject && a.Type != tJSON:
			// Data sources show what the object holds: a field the server
			// left out (omitempty) is its zero value, false rather than
			// null. Below, nil converts to that zero value.
		case a.ReadOnly || a.Computed || opts.keepZero:
			return tftypes.NewValue(typ, nil), nil
		}
	}

	switch a.Type {
	case tString:
		s := stringOf(x)
		if a.DateTime && !priorNull {
			var ps string
			if prior.As(&ps) == nil && sameInstant(ps, s) {
				return prior, nil
			}
		}
		return tftypes.NewValue(typ, s), nil
	case tInt64, tFloat64:
		f, err := numberOf(x)
		if err != nil {
			return tftypes.Value{}, err
		}
		return tftypes.NewValue(typ, f), nil
	case tBool:
		b, _ := x.(bool)
		return tftypes.NewValue(typ, b), nil
	case tJSON:
		if x == nil {
			x = map[string]any{}
		}
		if !priorNull {
			var ps string
			if prior.As(&ps) == nil && sameJSON(ps, x) {
				return prior, nil
			}
		}
		b, err := json.Marshal(x)
		if err != nil {
			return tftypes.Value{}, err
		}
		return tftypes.NewValue(typ, string(b)), nil
	case tList, tSet:
		items, _ := x.([]any)
		elems := make([]tftypes.Value, 0, len(items))
		for _, it := range items {
			e, err := primitiveFromAPI(a.Elem, it)
			if err != nil {
				return tftypes.Value{}, err
			}
			elems = append(elems, e)
		}
		if a.Type == tList && !priorNull {
			// Keep the configured order when the server sorted the same
			// elements differently.
			var pe []tftypes.Value
			if prior.As(&pe) == nil && sameMultiset(pe, elems) {
				return prior, nil
			}
		}
		return tftypes.NewValue(typ, elems), nil
	case tMap:
		items, _ := x.(map[string]any)
		elems := make(map[string]tftypes.Value, len(items))
		for k, it := range items {
			e, err := primitiveFromAPI(a.Elem, it)
			if err != nil {
				return tftypes.Value{}, err
			}
			elems[k] = e
		}
		return tftypes.NewValue(typ, elems), nil
	case tObject:
		m, _ := x.(map[string]any)
		return fromAPI(a.Attrs, m, prior, opts)
	case tListObject:
		items, _ := x.([]any)
		var priors []tftypes.Value
		if !priorNull {
			_ = prior.As(&priors)
		}
		elems := make([]tftypes.Value, 0, len(items))
		for i, it := range items {
			m, _ := it.(map[string]any)
			var p tftypes.Value
			if i < len(priors) {
				p = priors[i]
			} else {
				p = tftypes.NewValue(objectType(a.Attrs), nil)
			}
			e, err := fromAPI(a.Attrs, m, p, opts)
			if err != nil {
				return tftypes.Value{}, fmt.Errorf("[%d]: %w", i, err)
			}
			elems = append(elems, e)
		}
		return tftypes.NewValue(typ, elems), nil
	}
	return tftypes.Value{}, fmt.Errorf("unknown type %d", a.Type)
}

func primitiveFromAPI(t valueType, x any) (tftypes.Value, error) {
	typ := primitiveType(t)
	switch t {
	case tString:
		return tftypes.NewValue(typ, stringOf(x)), nil
	case tInt64, tFloat64:
		f, err := numberOf(x)
		if err != nil {
			return tftypes.Value{}, err
		}
		return tftypes.NewValue(typ, f), nil
	case tBool:
		b, _ := x.(bool)
		return tftypes.NewValue(typ, b), nil
	}
	return tftypes.Value{}, fmt.Errorf("unknown element type %d", t)
}

func stringOf(x any) string {
	switch v := x.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func numberOf(x any) (*big.Float, error) {
	switch v := x.(type) {
	case nil:
		return new(big.Float), nil
	case json.Number:
		f, _, err := big.ParseFloat(string(v), 10, 512, big.ToNearestEven)
		return f, err
	case float64:
		return big.NewFloat(v), nil
	case int64:
		return new(big.Float).SetInt64(v), nil
	case int:
		return new(big.Float).SetInt64(int64(v)), nil
	}
	return nil, fmt.Errorf("%v is not a number", x)
}

// isZero reports whether an API value is absent or its type's zero value.
func isZero(x any) bool {
	switch v := x.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case json.Number:
		f, err := v.Float64()
		return err == nil && f == 0
	case float64:
		return v == 0
	case []any:
		return len(v) == 0
	case map[string]any:
		for _, e := range v {
			if !isZero(e) {
				return false
			}
		}
		return true
	}
	return false
}

func sameInstant(a, b string) bool {
	ta, err1 := time.Parse(time.RFC3339Nano, a)
	tb, err2 := time.Parse(time.RFC3339Nano, b)
	return err1 == nil && err2 == nil && ta.Equal(tb)
}

func sameJSON(s string, x any) bool {
	var a any
	if err := json.Unmarshal([]byte(s), &a); err != nil {
		return false
	}
	b, err := json.Marshal(x)
	if err != nil {
		return false
	}
	var c any
	if err := json.Unmarshal(b, &c); err != nil {
		return false
	}
	return reflect.DeepEqual(a, c)
}

func sameMultiset(a, b []tftypes.Value) bool {
	if len(a) != len(b) {
		return false
	}
	key := func(vs []tftypes.Value) []string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = v.String()
		}
		sort.Strings(out)
		return out
	}
	return slices.Equal(key(a), key(b))
}

// apiFieldPath turns a field name from a 422 answer (name,
// from_locations.countries, entries[3]) into the attribute's path segments.
// It returns false when the field is not an attribute.
func apiFieldSteps(attrs []*attrSpec, field string) ([]fieldStep, bool) {
	var steps []fieldStep
	cur := attrs
	for _, part := range strings.Split(field, ".") {
		name, idx, hasIdx := strings.Cut(part, "[")
		a := attrByJSON(cur, name)
		if a == nil {
			return nil, false
		}
		step := fieldStep{name: a.Name, index: -1}
		if hasIdx {
			var i int
			if _, err := fmt.Sscanf(strings.TrimSuffix(idx, "]"), "%d", &i); err == nil && (a.Type == tList || a.Type == tListObject) {
				step.index = i
			}
		}
		steps = append(steps, step)
		cur = a.Attrs
	}
	return steps, len(steps) > 0
}

type fieldStep struct {
	name  string
	index int
}

// valueToSet is a write-only value to send by PUT after an update.
type valueToSet struct {
	attr  *attrSpec
	value string
}

// valuesToSet lists the write-only values with a SetPath whose version
// changed between state and plan. A null value cannot be sent (Testudo
// keeps the last one); it is reported with set false.
func valuesToSet(attrs []*attrSpec, plan, config, state tftypes.Value) (out []valueToSet, cleared []string, err error) {
	p, _ := objectAttrs(plan)
	c, _ := objectAttrs(config)
	st, _ := objectAttrs(state)
	for _, a := range attrs {
		if !a.WriteOnly || a.SetPath == "" || a.VersionAttr == "" {
			continue
		}
		creating := len(st) == 0
		if creating && !a.SetOnCreate {
			continue // it went in the create body
		}
		if !creating && p[a.VersionAttr].Equal(st[a.VersionAttr]) {
			continue
		}
		v, ok := c[a.Name]
		if !ok || v.IsNull() || !v.IsKnown() {
			if !creating {
				cleared = append(cleared, a.Name)
			}
			continue
		}
		var s string
		if err := v.As(&s); err != nil {
			return nil, nil, err
		}
		if s == "" {
			cleared = append(cleared, a.Name)
			continue
		}
		out = append(out, valueToSet{attr: a, value: s})
	}
	return out, cleared, nil
}

// keysCall picks the pre-create call for obj (the request body built from
// the plan) and builds its body: the Body fields of obj and the secret from
// the configuration. ok is false when no case applies.
func keysCall(cases []createKeysCase, obj map[string]any, config tftypes.Value) (c createKeysCase, body map[string]any, ok bool, err error) {
	cfg, _ := objectAttrs(config)
	for _, k := range cases {
		match := true
		for f, want := range k.When {
			if stringOf(obj[f]) != want {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		body = map[string]any{}
		for _, f := range k.Body {
			if v, ok := obj[f]; ok {
				body[f] = v
			}
		}
		if k.Secret != "" {
			v, ok := cfg[k.SecretAttr]
			if !ok || v.IsNull() || !v.IsKnown() {
				return k, nil, true, fmt.Errorf("%s is needed when %s", k.SecretAttr, whenText(k.When))
			}
			var s string
			if err := v.As(&s); err != nil {
				return k, nil, true, err
			}
			body[k.Secret] = s
		}
		return k, body, true, nil
	}
	return createKeysCase{}, nil, false, nil
}

func whenText(when map[string]string) string {
	parts := make([]string, 0, len(when))
	for f, v := range when {
		parts = append(parts, fmt.Sprintf("%s = %q", f, v))
	}
	sort.Strings(parts)
	return strings.Join(parts, " and ")
}

// versionChanged reports whether attribute name differs between plan and
// state.
func versionChanged(name string, plan, state tftypes.Value) bool {
	p, _ := objectAttrs(plan)
	s, _ := objectAttrs(state)
	return !p[name].Equal(s[name])
}
