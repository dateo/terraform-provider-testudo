// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// TestGolden runs the generator on testdata/openapi.json, a reduced schema
// with every construct the generator handles, and compares the output with
// testdata/golden. Run `go test ./internal/gen -update` after an intended
// change and review the diff.
func TestGolden(t *testing.T) {
	out := t.TempDir()
	examples := t.TempDir()
	err := Run(Options{Schema: "testdata/openapi.json", Kinds: "testdata/kinds.yaml", Out: out, Examples: examples})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][]byte{}
	for _, dir := range []string{out, examples} {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(dir, p)
			if dir == examples {
				rel = filepath.Join("examples", rel)
			}
			b, err := os.ReadFile(p)
			got[rel] = b
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	golden := "testdata/golden"
	if *update {
		if err := os.RemoveAll(golden); err != nil {
			t.Fatal(err)
		}
		for rel, b := range got {
			p := filepath.Join(golden, rel+".golden")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, b, 0o644); err != nil { //nolint:gosec // test data
				t.Fatal(err)
			}
		}
		return
	}

	want := map[string][]byte{}
	err = filepath.WalkDir(golden, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(golden, p)
		b, err := os.ReadFile(p)
		want[strings.TrimSuffix(rel, ".golden")] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, b := range got {
		w, ok := want[rel]
		switch {
		case !ok:
			t.Errorf("%s: generated but has no golden file (run with -update)", rel)
		case !bytes.Equal(b, w):
			t.Errorf("%s differs from its golden file (run with -update and review the diff)\n--- got ---\n%s", rel, b)
		}
	}
	for rel := range want {
		if _, ok := got[rel]; !ok {
			t.Errorf("%s: golden file but nothing generated", rel)
		}
	}
}

// TestMapping checks the mapping rules on the reduced schema directly, so a
// golden file that is updated without review still cannot change them
// unnoticed.
func TestMapping(t *testing.T) {
	kf, err := LoadKinds("testdata/kinds.yaml")
	if err != nil {
		t.Fatal(err)
	}
	kinds, err := Load("testdata/openapi.json", kf)
	if err != nil {
		t.Fatal(err)
	}
	w := kinds[0]
	if w.Path != "widgets" || w.Plural != "widgets" || w.TFName != "widget" {
		t.Errorf("names %+v", w)
	}
	z := kinds[1]
	if z.TFName != "site_zone" || z.Plural != "site_zones" || z.Path != "zones" {
		t.Errorf("renamed kind %+v", z)
	}
	attr := func(attrs []*Attr, name string) *Attr {
		t.Helper()
		for _, a := range attrs {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("no attribute %s", name)
		return nil
	}

	checks := []struct {
		name string
		ok   func(a *Attr) bool
	}{
		{"id", func(a *Attr) bool { return a.Computed && a.ReadOnly && a.UseStateForUnknown && !a.Optional }},
		{"version", func(a *Attr) bool { return a.Computed && a.ReadOnly && !a.UseStateForUnknown }},
		{"updated_at", func(a *Attr) bool { return a.ReadOnly && !a.UseStateForUnknown && a.DateTime }},
		{"name", func(a *Attr) bool { return a.Required && has(a.Validators, "RegexMatches") }},
		{"scope", func(a *Attr) bool {
			return a.Optional && a.Computed && strings.Contains(a.Default, `"global"`) && has(a.Validators, "site:[0-9a-f-]{36}")
		}},
		{"mode", func(a *Attr) bool { return a.Required && has(a.Validators, `stringvalidator.OneOf("simple", "url")`) }},
		{"url", func(a *Attr) bool { return a.Optional && !a.Computed }},
		{"port", func(a *Attr) bool {
			return a.Type == TInt64 && has(a.Validators, "int64validator.AtLeast(1)") && has(a.Validators, "AtMost(65535)")
		}},
		{"weight", func(a *Attr) bool { return a.Type == TFloat64 && strings.Contains(a.Description, "Unit: percent") }},
		{"at", func(a *Attr) bool { return strings.Contains(a.Description, "Format: `15:04`") }},
		{"zone", func(a *Attr) bool { return a.Type == TString && strings.Contains(a.Description, "`testudo_site_zone`") }},
		{"members", func(a *Attr) bool {
			return a.Type == TSet && a.Elem == TString && has(a.Validators, "setvalidator.SizeAtMost(8)") &&
				strings.Contains(a.Description, "`testudo_widget` or `testudo_site_zone`")
		}},
		{"tags", func(a *Attr) bool {
			return a.Type == TList && has(a.Validators, "listvalidator.SizeAtLeast(1)") && has(a.Validators, "ValueStringsAre(stringvalidator.OneOf")
		}},
		{"ports", func(a *Attr) bool { return a.Type == TList && a.Elem == TInt64 && has(a.Validators, "ValueInt64sAre") }},
		{"labels", func(a *Attr) bool { return a.Type == TMap && has(a.Validators, "mapvalidator.SizeAtMost(32)") }},
		{"password_wo", func(a *Attr) bool {
			return a.WriteOnly && a.Sensitive && a.Optional && a.JSON == "password" && a.VersionAttr == "password_wo_version"
		}},
		{"password_wo_version", func(a *Attr) bool { return a.WOVersion && a.Type == TInt64 && a.Optional }},
		{"owner_email", func(a *Attr) bool { return !a.Sensitive }},
		{"made_with", func(a *Attr) bool {
			return a.Type == TObject && a.Computed && a.Attrs[0].Computed && a.Attrs[0].ReadOnly
		}},
		{"health", func(a *Attr) bool { return a.Type == TObject && a.Optional }},
		{"backends", func(a *Attr) bool {
			return a.Type == TListObject && attr(a.Attrs, "address").Required && attr(a.Attrs, "weight").Default == "int64default.StaticInt64(1)"
		}},
		{"sources", func(a *Attr) bool {
			return a.Type == TListObject && has(a.Validators, "listvalidator.SizeAtMost(64)") &&
				attr(a.Attrs, "ref").Optional && attr(a.Attrs, "literal").Type == TString && attr(a.Attrs, "negate").Type == TBool &&
				strings.Contains(attr(a.Attrs, "ref").Description, "`testudo_widget` or `testudo_site_zone`")
		}},
		{"overrides", func(a *Attr) bool {
			v := attr(a.Attrs, "values")
			s := attr(a.Attrs, "scope")
			return a.Type == TListObject && v.Type == TJSON && has(s.Validators, `stringvalidator.NoneOf("global")`)
		}},
	}
	for _, c := range checks {
		if a := attr(w.Attrs, c.name); !c.ok(a) {
			b, _ := json.MarshalIndent(a, "", " ")
			t.Errorf("%s mapped wrong:\n%s", c.name, b)
		}
	}
	if _, err := json.Marshal(w); err != nil {
		t.Fatal(err)
	}

	// A read-only secret is hidden: no attribute, listed for masking.
	for _, a := range w.Attrs {
		if a.JSON == "key_ref" {
			t.Errorf("key_ref became attribute %s", a.Name)
		}
	}
	if strings.Join(w.Hidden, ",") != "key_ref" || w.CreateKeys != "widget-key" {
		t.Errorf("hidden %v, create_keys %q", w.Hidden, w.CreateKeys)
	}
	// A computed field is set by create_keys: computed, kept, no input.
	if pk := attr(w.Attrs, "pubkey"); !pk.Computed || pk.Required || pk.Optional || !pk.UseStateForUnknown {
		t.Errorf("pubkey %+v", pk)
	}

	// A kind whose scopes exclude global needs scope set.
	if s := attr(z.Attrs, "scope"); !s.Required || s.Default != "" {
		t.Errorf("scope without global: %+v", s)
	}
	// write_only_value: <field>_wo (write-only, with the PUT path) and its
	// version, though the field is not in the schema.
	if wo := attr(z.Attrs, "secret_wo"); !wo.WriteOnly || !wo.Sensitive || wo.JSON != "secret" || wo.SetPath != "zones/{id}/secret" || wo.VersionAttr != "secret_wo_version" {
		t.Errorf("secret_wo %+v", wo)
	}
	if v := attr(z.Attrs, "secret_wo_version"); !v.WOVersion || v.Type != TInt64 {
		t.Errorf("secret_wo_version %+v", v)
	}

	wantConds := map[string]Condition{
		"url":           {Kind: "requiredIf", Target: `path.MatchRoot("url")`, Other: "mode", Values: []string{"url"}},
		"gateway":       {Kind: "requiredWithout", Target: `path.MatchRoot("gateway")`, Other: "gateway_group", Values: []string{}},
		"gateway_group": {Kind: "excludedWith", Target: `path.MatchRoot("gateway_group")`, Other: "gateway", Values: []string{}},
		"mail_from":     {Kind: "requiredWith", Target: `path.MatchRoot("mail_from")`, Other: "mail_to", Values: []string{}},
		"health.path":   {Kind: "requiredIf", Target: `path.MatchRoot("health").AtName("path")`, Other: "type", Values: []string{"http"}},
	}
	if len(w.Conditions) != len(wantConds) {
		t.Errorf("conditions %+v", w.Conditions)
	}
	for _, c := range w.Conditions {
		found := false
		for _, want := range wantConds {
			if c.Target == want.Target {
				found = true
				if c.Kind != want.Kind || c.Other != want.Other || strings.Join(c.Values, ",") != strings.Join(want.Values, ",") {
					t.Errorf("condition %+v, want %+v", c, want)
				}
			}
		}
		if !found {
			t.Errorf("unexpected condition %+v", c)
		}
	}
}

func has(vs []string, sub string) bool {
	for _, v := range vs {
		if strings.Contains(v, sub) {
			return true
		}
	}
	return false
}

// TestRejectsUnknownConstructs makes sure the generator fails loudly on a
// schema construct it does not map, instead of dropping it.
func TestRejectsUnknownConstructs(t *testing.T) {
	cases := map[string]struct {
		prop string
		want string
	}{
		"oneOf":              {`{"oneOf":[{"type":"string"},{"type":"integer"}]}`, "unsupported schema keywords [oneOf]"},
		"new extension":      {`{"type":"string","x-new":true}`, "unsupported schema keywords [x-new]"},
		"type list":          {`{"type":["string","null"]}`, "unsupported type"},
		"secret int":         {`{"type":"integer","x-secret":true}`, "x-secret on a tInt64"},
		"hidden nested":      {`{"type":"object","properties":{"k":{"type":"string","readOnly":true,"x-secret":true}}}`, "read-only x-secret is supported only as a top-level string"},
		"bad condition":      {`{"type":"string","x-required-if":"Nope x"}`, `names field "Nope"`},
		"free-form array":    {`{"type":"array","items":{"type":"object"}}`, "array of free-form objects"},
		"array w/o items":    {`{"type":"array"}`, "array without items"},
		"reserved attribute": {`{"type":"string"}`, "reserved by Terraform"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			propName := "field"
			if name == "reserved attribute" {
				propName = "count"
			}
			dir := t.TempDir()
			schema := `{"paths":{"/api/v1/things/{id}":{"get":{"responses":{"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Thing"}}}}}},"put":{}}},
"components":{"schemas":{"Thing":{"type":"object","x-kind":"thing","properties":{"` + propName + `":` + tc.prop + `}}}}}`
			if err := os.WriteFile(filepath.Join(dir, "openapi.json"), []byte(schema), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "kinds.yaml"), []byte("kinds:\n  - kind: thing\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			err := Run(Options{Schema: filepath.Join(dir, "openapi.json"), Kinds: filepath.Join(dir, "kinds.yaml"), Out: dir})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestMatchesOverride checks that a matches entry must name a reference
// array, so it cannot outlive the schema fix it stands in for.
func TestMatchesOverride(t *testing.T) {
	for name, tc := range map[string]struct {
		field, want string
	}{
		"schema fixed":  {"overrides", "remove it from matches"},
		"unknown field": {"nope", `matches lists "nope"`},
	} {
		kf := &KindsFile{Kinds: []KindConfig{{Kind: "widget", Matches: []string{tc.field}}, {Kind: "zone"}}}
		if _, err := Load("testdata/openapi.json", kf); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

// TestCreateKeysChecks: create_keys must name a POST whose answer holds
// only hidden and computed fields, so no secret it returns reaches state.
func TestCreateKeysChecks(t *testing.T) {
	for name, tc := range map[string]struct {
		kc   KindConfig
		want string
	}{
		"answer leaks a field": {KindConfig{Kind: "widget", CreateKeys: "leaky-key", Computed: []string{"pubkey"}},
			`answers "private_key", which is neither a hidden secret nor listed under computed`},
		"no such path":     {KindConfig{Kind: "widget", CreateKeys: "nope", Computed: []string{"pubkey"}}, "no path /api/v1/nope"},
		"computed alone":   {KindConfig{Kind: "widget", Computed: []string{"pubkey"}}, "computed needs create_keys"},
		"computed unknown": {KindConfig{Kind: "widget", CreateKeys: "widget-key", Computed: []string{"pubkey", "nope"}}, `computed lists "nope"`},
	} {
		kf := &KindsFile{Kinds: []KindConfig{tc.kc, {Kind: "zone"}}}
		if _, err := Load("testdata/openapi.json", kf); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestWriteOnlyValueChecks(t *testing.T) {
	for name, tc := range map[string]struct {
		wv   WriteOnlyValue
		want string
	}{
		"field in schema": {WriteOnlyValue{Field: "name", Set: "zones/{id}/secret"}, `"name" is in the schema`},
		"no such path":    {WriteOnlyValue{Field: "secret", Set: "zones/{id}/nope"}, "no path /api/v1/zones/{id}/nope"},
		"no PUT":          {WriteOnlyValue{Field: "secret", Set: "zones/{id}/getonly"}, "has no PUT"},
		"incomplete":      {WriteOnlyValue{Field: "secret"}, "needs field and set"},
		"bad method":      {WriteOnlyValue{Field: "secret", Set: "zones/{id}/secret", Method: "PATCH"}, `method "PATCH"`},
		"no POST":         {WriteOnlyValue{Field: "secret", Set: "zones/{id}/secret", Method: "POST"}, "has no POST"},
		"bad on_create":   {WriteOnlyValue{Field: "secret", Set: "zones/{id}/secret", OnCreate: "later"}, `on_create "later"`},
	} {
		wv := tc.wv
		kf := &KindsFile{Kinds: []KindConfig{{Kind: "widget", Matches: []string{"sources"}, CreateKeys: "widget-key", Computed: []string{"pubkey"}}, {Kind: "zone", WriteOnlyValue: &wv}}}
		if _, err := Load("testdata/openapi.json", kf); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestKindsFileErrors(t *testing.T) {
	for name, body := range map[string]string{
		"unknown key":  "kinds:\n  - kind: zone\n    plurals: x\n",
		"no kind":      "kinds:\n  - name: x\n",
		"listed twice": "kinds:\n  - kind: zone\n  - kind: zone\n",
	} {
		p := filepath.Join(t.TempDir(), "kinds.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKinds(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	kf := &KindsFile{Kinds: []KindConfig{{Kind: "nope"}}}
	if _, err := Load("testdata/openapi.json", kf); err == nil || !strings.Contains(err.Error(), `no schema has x-kind "nope"`) {
		t.Errorf("unknown kind: %v", err)
	}
}

// TestRemovesStaleFiles checks that a kind taken out of kinds.yaml loses
// its generated file.
func TestRemovesStaleFiles(t *testing.T) {
	out := t.TempDir()
	stale := filepath.Join(out, "zz_generated_gone.go")
	if err := os.WriteFile(stale, []byte("package provider\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(out, "handwritten.go")
	if err := os.WriteFile(keep, []byte("package provider\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Schema: "testdata/openapi.json", Kinds: "testdata/kinds.yaml", Out: out}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale generated file kept")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("hand-written file removed")
	}
}

// TestCreateKeysByAndReplace covers create_keys_by, optional_computed and
// replace_on, and their refusals.
func TestCreateKeysByAndReplace(t *testing.T) {
	base := func() KindConfig {
		return KindConfig{Kind: "widget", Matches: []string{"sources"}, CreateKeys: "widget-key", Computed: []string{"pubkey"}}
	}
	kc := base()
	kc.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"mode": "url"}, Path: "widget-issue", Body: []string{"name"},
		Secret: &KeysSecret{Field: "cert_key", Description: "The key."}}}
	kc.OptionalComputed = []string{"url"}
	kc.ReplaceOn = []string{"name", "url"}
	kinds, err := Load("testdata/openapi.json", &KindsFile{Kinds: []KindConfig{kc, {Kind: "zone"}}})
	if err != nil {
		t.Fatal(err)
	}
	w := kinds[0]
	byName := map[string]*Attr{}
	for _, a := range w.Attrs {
		byName[a.Name] = a
	}
	if a := byName["cert_key_wo"]; a == nil || !a.WriteOnly || !a.KeysOnly || !a.Sensitive {
		t.Errorf("cert_key_wo %+v", a)
	}
	if a := byName["url"]; !a.Optional || !a.Computed || a.Replace != "configured" {
		t.Errorf("url %+v", a)
	}
	if a := byName["name"]; a.Replace != "always" {
		t.Errorf("name %+v", a)
	}
	if len(w.CreateKeysBy) != 1 || w.CreateKeysBy[0].Path != "widget-issue" {
		t.Errorf("create_keys_by %+v", w.CreateKeysBy)
	}

	// A case without when always applies; rotate adds a version.
	kc = base()
	kc.CreateKeysBy = []CreateKeysCase{{Path: "widget-issue", Secret: &KeysSecret{Field: "cert_key", Rotate: true}}}
	kinds, err = Load("testdata/openapi.json", &KindsFile{Kinds: []KindConfig{kc, {Kind: "zone"}}})
	if err != nil {
		t.Fatal(err)
	}
	byName = map[string]*Attr{}
	for _, a := range kinds[0].Attrs {
		byName[a.Name] = a
	}
	if a, v := byName["cert_key_wo"], byName["cert_key_wo_version"]; a == nil || v == nil || a.VersionAttr != v.Name || !v.WOVersion || v.Type != TInt64 {
		t.Errorf("rotate: cert_key_wo %+v, version %+v", a, v)
	}
	if c := kinds[0].CreateKeysBy; len(c) != 1 || len(c[0].When) != 0 {
		t.Errorf("no when: %+v", c)
	}

	for name, tc := range map[string]struct {
		edit func(*KindConfig)
		want string
	}{
		"no path": {func(k *KindConfig) {
			k.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"mode": "url"}}}
		}, `needs a path`},
		"answer not a field": {func(k *KindConfig) {
			k.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"mode": "url"}, Path: "leaky-key"}}
		}, `answers "private_key", which is not a field of the object`},
		"when unknown": {func(k *KindConfig) {
			k.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"nope": "x"}, Path: "widget-issue"}}
		}, `when names "nope"`},
		"body unknown": {func(k *KindConfig) {
			k.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"mode": "url"}, Path: "widget-issue", Body: []string{"nope"}}}
		}, `body names "nope"`},
		"secret in schema": {func(k *KindConfig) {
			k.CreateKeysBy = []CreateKeysCase{{When: map[string]string{"mode": "url"}, Path: "widget-issue", Secret: &KeysSecret{Field: "name"}}}
		}, `secret "name" is in the schema`},
		"optional_computed unknown": {func(k *KindConfig) { k.OptionalComputed = []string{"nope"} }, `optional_computed lists "nope"`},
		"replace_on unknown":        {func(k *KindConfig) { k.ReplaceOn = []string{"nope"} }, `replace_on lists "nope"`},
	} {
		k := base()
		tc.edit(&k)
		if _, err := Load("testdata/openapi.json", &KindsFile{Kinds: []KindConfig{k, {Kind: "zone"}}}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

// TestDataSourceOnly: a data_source_only kind has data sources and no
// resource, and refuses the options that only a resource uses.
func TestDataSourceOnly(t *testing.T) {
	kinds, err := Load("testdata/openapi.json", &KindsFile{Kinds: []KindConfig{{Kind: "zone", DataSourceOnly: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if !kinds[0].DataSourceOnly {
		t.Fatal("DataSourceOnly not carried into the kind")
	}
	src, err := EmitKind(kinds[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func newZoneDataSource()", "func newZonesDataSource()", "There is no `testudo_zone` resource"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unwanted := range []string{"newZoneResource", "ResourceSchema", "ConfigValidators", "terraform-plugin-framework/resource\""} {
		if strings.Contains(string(src), unwanted) {
			t.Errorf("data-source-only kind has %q", unwanted)
		}
	}
	reg, err := EmitRegistry(kinds)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(reg), "newZoneResource") || !strings.Contains(string(reg), "newZoneDataSource") {
		t.Errorf("registry:\n%s", reg)
	}
	ex := t.TempDir()
	if err := writeExamples(ex, kinds[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ex, "resources")); !os.IsNotExist(err) {
		t.Error("examples for a resource written")
	}

	_, err = Load("testdata/openapi.json", &KindsFile{Kinds: []KindConfig{{Kind: "zone", DataSourceOnly: true, ReplaceOn: []string{"name"}}}})
	if err == nil || !strings.Contains(err.Error(), "data_source_only has no resource") {
		t.Errorf("replace_on with data_source_only: err = %v", err)
	}
}
