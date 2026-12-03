// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testAttrs covers every attribute type the generator emits.
var testAttrs = []*attrSpec{
	{Name: "id", JSON: "id", Type: tString, ReadOnly: true},
	{Name: "name", JSON: "name", Type: tString},
	{Name: "count", JSON: "count", Type: tInt64},
	{Name: "ratio", JSON: "ratio", Type: tFloat64},
	{Name: "enabled", JSON: "enabled", Type: tBool},
	{Name: "starts_at", JSON: "starts_at", Type: tString, DateTime: true},
	{Name: "entries", JSON: "entries", Type: tList, Elem: tString},
	{Name: "zones", JSON: "zones", Type: tSet, Elem: tString},
	{Name: "labels", JSON: "labels", Type: tMap, Elem: tString},
	{Name: "scope", JSON: "scope", Type: tString, Computed: true},
	{Name: "loc", JSON: "loc", Type: tObject, Attrs: []*attrSpec{
		{Name: "countries", JSON: "countries", Type: tList, Elem: tString},
	}},
	{Name: "overrides", JSON: "overrides", Type: tListObject, Attrs: []*attrSpec{
		{Name: "scope", JSON: "scope", Type: tString},
		{Name: "values", JSON: "values", Type: tJSON},
	}},
	{Name: "secret_wo", JSON: "secret", Type: tString, WriteOnly: true, VersionAttr: "secret_wo_version"},
	{Name: "secret_wo_version", JSON: "secret", Type: tInt64, WOVersion: true},
	{Name: "version", JSON: "version", Type: tInt64, ReadOnly: true},
}

func testObj(t *testing.T, vals map[string]tftypes.Value) tftypes.Value {
	t.Helper()
	typ := objectType(testAttrs)
	all := map[string]tftypes.Value{}
	for name, at := range typ.AttributeTypes {
		all[name] = tftypes.NewValue(at, nil)
	}
	for k, v := range vals {
		all[k] = v
	}
	return tftypes.NewValue(typ, all)
}

func strList(vs ...string) tftypes.Value {
	out := make([]tftypes.Value, len(vs))
	for i, v := range vs {
		out[i] = tftypes.NewValue(tftypes.String, v)
	}
	return tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, out)
}

func strSet(vs ...string) tftypes.Value {
	out := make([]tftypes.Value, len(vs))
	for i, v := range vs {
		out[i] = tftypes.NewValue(tftypes.String, v)
	}
	return tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, out)
}

func num(n int64) tftypes.Value { return tftypes.NewValue(tftypes.Number, n) }

func overridesValue(scope, values string) tftypes.Value {
	ot := objectType(attrNamed(testAttrs, "overrides").Attrs)
	return tftypes.NewValue(tftypes.List{ElementType: ot}, []tftypes.Value{
		tftypes.NewValue(ot, map[string]tftypes.Value{
			"scope":  tftypes.NewValue(tftypes.String, scope),
			"values": tftypes.NewValue(tftypes.String, values),
		}),
	})
}

func TestToAPI(t *testing.T) {
	t.Parallel()
	locType := objectType(attrNamed(testAttrs, "loc").Attrs)
	plan := testObj(t, map[string]tftypes.Value{
		"id":        tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"name":      tftypes.NewValue(tftypes.String, "web"),
		"count":     num(3),
		"ratio":     tftypes.NewValue(tftypes.Number, 0.5),
		"enabled":   tftypes.NewValue(tftypes.Bool, false),
		"entries":   strList("b", "a"),
		"zones":     strSet("z1"),
		"labels":    tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{"env": tftypes.NewValue(tftypes.String, "prod")}),
		"scope":     tftypes.NewValue(tftypes.String, "global"),
		"loc":       tftypes.NewValue(locType, map[string]tftypes.Value{"countries": strList("DE")}),
		"overrides": overridesValue("site:00000000-0000-4000-8000-000000000001", `{"enabled": true}`),
		"version":   tftypes.NewValue(tftypes.Number, tftypes.UnknownValue),
	})
	config := testObj(t, map[string]tftypes.Value{"secret_wo": tftypes.NewValue(tftypes.String, "hunter2")})

	got, err := toAPI(testAttrs, apiInput{plan: plan, config: config})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name": "web", "count": int64(3), "ratio": 0.5, "enabled": false,
		"entries": []any{"b", "a"}, "zones": []any{"z1"}, "labels": map[string]any{"env": "prod"},
		"scope": "global", "loc": map[string]any{"countries": []any{"DE"}},
		"overrides": []any{map[string]any{"scope": "site:00000000-0000-4000-8000-000000000001", "values": map[string]any{"enabled": true}}},
		"secret":    "hunter2",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestToAPISecretOnUpdate(t *testing.T) {
	t.Parallel()
	config := testObj(t, map[string]tftypes.Value{"secret_wo": tftypes.NewValue(tftypes.String, "new")})
	state := testObj(t, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "x"), "secret_wo_version": num(1)})

	// Version unchanged: the mask keeps the stored secret.
	same := testObj(t, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "x"), "secret_wo_version": num(1)})
	got, err := toAPI(testAttrs, apiInput{plan: same, config: config, state: state})
	if err != nil {
		t.Fatal(err)
	}
	if got["secret"] != secretMask {
		t.Errorf("unchanged version sent %v", got["secret"])
	}
	// Version changed: the new value goes out.
	bumped := testObj(t, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "x"), "secret_wo_version": num(2)})
	got, _ = toAPI(testAttrs, apiInput{plan: bumped, config: config, state: state})
	if got["secret"] != "new" {
		t.Errorf("changed version sent %v", got["secret"])
	}
	if _, ok := got["secret_wo_version"]; ok {
		t.Error("the version attribute was sent")
	}
}

func apiObject(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := decodeTestJSON(s, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func decodeTestJSON(s string, v any) error {
	d := json.NewDecoder(stringsReader(s))
	d.UseNumber()
	return d.Decode(v)
}

func TestFromAPIZeroStaysNull(t *testing.T) {
	t.Parallel()
	// The configuration set only name; the server answers with zero values
	// for everything else, as Go's encoder does without omitempty.
	obj := apiObject(t, `{"id":"i1","name":"web","count":0,"ratio":0,"enabled":false,"starts_at":"",
		"entries":[],"zones":null,"labels":{},"scope":"global","loc":{"countries":[]},"overrides":[],
		"secret":"********","version":4}`)
	prior := testObj(t, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "web")})
	v, err := fromAPI(testAttrs, obj, prior, fromAPIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]tftypes.Value
	_ = v.As(&got)
	for _, n := range []string{"count", "ratio", "enabled", "starts_at", "entries", "zones", "labels", "loc", "overrides", "secret_wo", "secret_wo_version"} {
		if !got[n].IsNull() {
			t.Errorf("%s = %s, want null", n, got[n])
		}
	}
	for n, want := range map[string]tftypes.Value{
		"id": tftypes.NewValue(tftypes.String, "i1"), "scope": tftypes.NewValue(tftypes.String, "global"), "version": num(4),
	} {
		if !got[n].Equal(want) {
			t.Errorf("%s = %s, want %s", n, got[n], want)
		}
	}
}

func TestFromAPIKeepsConfiguredZero(t *testing.T) {
	t.Parallel()
	// enabled = false and entries = [] were configured; the server leaves
	// both out (omitempty). They must stay false and [], not become null.
	prior := testObj(t, map[string]tftypes.Value{
		"enabled": tftypes.NewValue(tftypes.Bool, false),
		"entries": strList(),
	})
	v, err := fromAPI(testAttrs, apiObject(t, `{"id":"i1"}`), prior, fromAPIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]tftypes.Value
	_ = v.As(&got)
	if !got["enabled"].Equal(tftypes.NewValue(tftypes.Bool, false)) || !got["entries"].Equal(strList()) {
		t.Errorf("enabled %s, entries %s", got["enabled"], got["entries"])
	}
}

func TestFromAPIShowsDrift(t *testing.T) {
	t.Parallel()
	// Someone set count in the console: a non-zero value shows even though
	// the configuration leaves it out.
	v, err := fromAPI(testAttrs, apiObject(t, `{"count":7}`), testObj(t, nil), fromAPIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]tftypes.Value
	_ = v.As(&got)
	if !got["count"].Equal(num(7)) {
		t.Errorf("count %s", got["count"])
	}
}

func TestFromAPIKeepsConfiguredSpelling(t *testing.T) {
	t.Parallel()
	prior := testObj(t, map[string]tftypes.Value{
		"starts_at": tftypes.NewValue(tftypes.String, "2026-12-01T10:00:00+01:00"),
		"entries":   strList("b", "a"),
		"overrides": overridesValue("site:x", `{ "enabled" : true }`),
	})
	obj := apiObject(t, `{"starts_at":"2026-12-01T09:00:00Z","entries":["a","b"],
		"overrides":[{"scope":"site:x","values":{"enabled":true}}]}`)
	v, err := fromAPI(testAttrs, obj, prior, fromAPIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]tftypes.Value
	_ = v.As(&got)
	_ = prior.As(&want)
	for _, n := range []string{"starts_at", "entries", "overrides"} {
		if !got[n].Equal(want[n]) {
			t.Errorf("%s = %s, want the configured %s", n, got[n], want[n])
		}
	}

	// A different instant or different elements do change.
	obj = apiObject(t, `{"starts_at":"2026-12-01T10:00:00Z","entries":["a","c"]}`)
	v, _ = fromAPI(testAttrs, obj, prior, fromAPIOptions{})
	_ = v.As(&got)
	if got["starts_at"].Equal(want["starts_at"]) || !got["entries"].Equal(strList("a", "c")) {
		t.Errorf("starts_at %s, entries %s", got["starts_at"], got["entries"])
	}
}

func TestFromAPIKeepZeroForDataSources(t *testing.T) {
	t.Parallel()
	v, err := fromAPI(dataAttrs(testAttrs), apiObject(t, `{"enabled":false,"count":0,"name":"x"}`), tftypes.Value{}, fromAPIOptions{keepZero: true})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]tftypes.Value
	_ = v.As(&got)
	if !got["enabled"].Equal(tftypes.NewValue(tftypes.Bool, false)) || !got["count"].Equal(num(0)) {
		t.Errorf("enabled %s, count %s", got["enabled"], got["count"])
	}
	if _, ok := got["secret_wo"]; ok {
		t.Error("a data source shows a secret attribute")
	}
	// Left out by the server (omitempty): the zero value, not null.
	if !got["entries"].Equal(strList()) || !got["ratio"].Equal(num(0)) {
		t.Errorf("absent entries = %s, ratio = %s, want [] and 0", got["entries"], got["ratio"])
	}
	if !got["loc"].IsNull() {
		t.Errorf("absent nested object = %s, want null", got["loc"])
	}
}

func TestAPIFieldSteps(t *testing.T) {
	t.Parallel()
	for field, want := range map[string][]fieldStep{
		"name":                {{name: "name", index: -1}},
		"loc.countries":       {{name: "loc", index: -1}, {name: "countries", index: -1}},
		"entries[3]":          {{name: "entries", index: 3}},
		"overrides[0].values": {{name: "overrides", index: 0}, {name: "values", index: -1}},
	} {
		got, ok := apiFieldSteps(testAttrs, field)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v", field, got, ok)
		}
	}
	for _, field := range []string{"nope", "secret", "loc.nope"} {
		if _, ok := apiFieldSteps(testAttrs, field); ok {
			t.Errorf("%s resolved", field)
		}
	}
}
