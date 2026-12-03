// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

// Package gen generates the provider's resources and data sources from
// Testudo's OpenAPI document (api/openapi.json) for the kinds listed in
// kinds.yaml.
package gen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// KindsFile is kinds.yaml.
type KindsFile struct {
	Kinds []KindConfig `yaml:"kinds"`
}

// KindConfig selects one kind and its Terraform names.
type KindConfig struct {
	// Kind is the schema's x-kind, such as filter_rule.
	Kind string `yaml:"kind"`
	// Name is the Terraform name without the testudo_ prefix; default Kind.
	Name string `yaml:"name,omitempty"`
	// Plural names the list data source; default: the API path segment
	// with underscores.
	Plural string `yaml:"plural,omitempty"`
	// Rename maps an API field (dotted for nested ones) to another
	// Terraform attribute name, for names Terraform reserves.
	Rename map[string]string `yaml:"rename,omitempty"`
	// Matches lists array fields that Testudo sends as Match objects
	// ({"ref"}, {"literal"}, "negate") although the schema describes them
	// as arrays of reference strings (dateo/testudo#39). They become a
	// list of {ref, literal, negate}. Remove an entry once the schema says
	// so itself: the generator then refuses it.
	Matches []string `yaml:"matches,omitempty"`
	// CreateKeys is an API path below /api/v1 that the provider POSTs to
	// before it creates an object; the fields of the answer go into the
	// create request. wg_tunnel uses wg/tunnel-key: Testudo makes the
	// private key in the node's secret store and answers with the entry's
	// name and the public key, so the key never leaves the node.
	CreateKeys string `yaml:"create_keys,omitempty"`
	// Computed lists top-level fields that CreateKeys supplies instead of
	// the user. They are read back into state.
	Computed []string `yaml:"computed,omitempty"`
	// CreateKeysBy are pre-create calls chosen by the plan's values (a
	// certificate: pki/issue for source internal_ca, pki/import for source
	// import). Each sends Body fields of the plan, and optionally a
	// write-only secret that is not in the schema, to Path; the answer goes
	// into the create request.
	CreateKeysBy []CreateKeysCase `yaml:"create_keys_by,omitempty"`
	// OptionalComputed lists top-level fields the user may set or the
	// server fills in (a certificate's chain_pem).
	OptionalComputed []string `yaml:"optional_computed,omitempty"`
	// ReplaceOn lists top-level fields whose change replaces the object
	// (an issued certificate covers fixed names).
	ReplaceOn []string `yaml:"replace_on,omitempty"`
	// WriteOnlyValue is a secret the API takes but that is not in the
	// schema: a credential's value. It becomes <field>_wo (write-only,
	// never in state) and <field>_wo_version.
	WriteOnlyValue *WriteOnlyValue `yaml:"write_only_value,omitempty"`
	// DataSourceOnly serves the kind as data sources only, no resource:
	// for objects where a wrong apply or destroy would do harm Terraform
	// should not risk (a cluster's membership or failover), or that the
	// engine keeps itself.
	DataSourceOnly bool `yaml:"data_source_only,omitempty"`
}

// CreateKeysCase is one conditional pre-create call.
type CreateKeysCase struct {
	When   map[string]string `yaml:"when"`
	Path   string            `yaml:"path"`
	Body   []string          `yaml:"body,omitempty"`
	Secret *KeysSecret       `yaml:"secret,omitempty"`
}

// KeysSecret is a secret sent only in a pre-create call: <field>_wo,
// write-only, never in the object or in state.
type KeysSecret struct {
	Field       string `yaml:"field"`
	Description string `yaml:"description"`
	// Rotate adds <field>_wo_version: when it changes, an update makes the
	// call again and sends the new hidden fields it answers (a new
	// client_secret_ref) instead of the mask.
	Rotate bool `yaml:"rotate,omitempty"`
}

// WriteOnlyValue says how a secret outside the schema travels.
type WriteOnlyValue struct {
	// Field is its name in a create body ("value").
	Field string `yaml:"field"`
	// Set is the API path below /api/v1 that takes a new value on update,
	// with {id} for the object's id; the update body never carries it.
	Set string `yaml:"set"`
	// Description is the attribute's documentation.
	Description string `yaml:"description"`
	// Method is the HTTP method of Set: PUT (default) or POST.
	Method string `yaml:"method,omitempty"`
	// OnCreate says how a create sends it: "body" (default, in the create
	// body) or "set" (by Set, after the create; for kinds whose create body
	// does not take it, such as a user's password).
	OnCreate string `yaml:"on_create,omitempty"`
}

// LoadKinds reads kinds.yaml.
func LoadKinds(path string) (*KindsFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var k KindsFile
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&k); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, kc := range k.Kinds {
		if kc.Kind == "" {
			return nil, fmt.Errorf("%s: an entry has no kind", path)
		}
		if seen[kc.Kind] {
			return nil, fmt.Errorf("%s: kind %s is listed twice", path, kc.Kind)
		}
		seen[kc.Kind] = true
	}
	return &k, nil
}

// schemaNode is the subset of JSON Schema and Testudo's extensions the
// generator understands. Anything else in a property is an error (see
// knownKeys), so a new construct in the schema cannot be dropped silently.
type schemaNode struct {
	Type                 any                    `json:"type"`
	Format               string                 `json:"format"`
	Title                string                 `json:"title"`
	Description          string                 `json:"description"`
	ReadOnly             bool                   `json:"readOnly"`
	Required             []string               `json:"required"`
	Properties           map[string]*schemaNode `json:"properties"`
	Items                *schemaNode            `json:"items"`
	AdditionalProperties json.RawMessage        `json:"additionalProperties"`
	Enum                 []any                  `json:"enum"`
	Default              any                    `json:"default"`
	Not                  *schemaNode            `json:"not"`
	Const                any                    `json:"const"`
	MinLength            *int64                 `json:"minLength"`
	MaxLength            *int64                 `json:"maxLength"`
	Pattern              string                 `json:"pattern"`
	Minimum              *float64               `json:"minimum"`
	Maximum              *float64               `json:"maximum"`
	MinItems             *int64                 `json:"minItems"`
	MaxItems             *int64                 `json:"maxItems"`
	MinProperties        *int64                 `json:"minProperties"`
	MaxProperties        *int64                 `json:"maxProperties"`

	XKind            string   `json:"x-kind"`
	XRef             string   `json:"x-ref"`
	XSecret          bool     `json:"x-secret"`
	XSensitive       string   `json:"x-sensitive"`
	XScopes          []string `json:"x-scopes"`
	XRequiredIf      string   `json:"x-required-if"`
	XRequiredWith    string   `json:"x-required-with"`
	XRequiredWithout string   `json:"x-required-without"`
	XExcludedWith    string   `json:"x-excluded-with"`
	XUnit            string   `json:"x-unit"`
	XDatetime        string   `json:"x-datetime"`
	XRule            string   `json:"x-rule"`
	XRole            string   `json:"x-role"`
	XMenu            string   `json:"x-menu"`

	raw map[string]json.RawMessage
}

// knownKeys are the keywords schemaNode handles. x-rule, x-role and x-menu
// are informational: x-rule names the server's validation, which the
// pattern already carries; x-role and x-menu are for the console.
var knownKeys = map[string]bool{
	"type": true, "format": true, "title": true, "description": true, "readOnly": true,
	"required": true, "properties": true, "items": true, "additionalProperties": true,
	"enum": true, "default": true, "not": true, "const": true,
	"minLength": true, "maxLength": true, "pattern": true, "minimum": true, "maximum": true,
	"minItems": true, "maxItems": true, "minProperties": true, "maxProperties": true,
	"x-kind": true, "x-ref": true, "x-secret": true, "x-sensitive": true, "x-scopes": true,
	"x-required-if": true, "x-required-with": true, "x-required-without": true, "x-excluded-with": true,
	"x-unit": true, "x-datetime": true, "x-rule": true, "x-role": true, "x-menu": true,
}

func (n *schemaNode) UnmarshalJSON(b []byte) error {
	type plain schemaNode
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*n = schemaNode(p)
	return json.Unmarshal(b, &n.raw)
}

func (n *schemaNode) typeName() string {
	s, _ := n.Type.(string)
	return s
}

// additional returns the schema of a map's values, or nil.
func (n *schemaNode) additional() (*schemaNode, error) {
	if len(n.AdditionalProperties) == 0 || string(n.AdditionalProperties) == "false" || string(n.AdditionalProperties) == "true" {
		return nil, nil
	}
	var s schemaNode
	if err := json.Unmarshal(n.AdditionalProperties, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

type openAPI struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]*schemaNode `json:"schemas"`
	} `json:"components"`
}

// Kind is one kind ready for emitting.
type Kind struct {
	XKind, Schema string
	// TFName, Plural: testudo_<TFName>, testudo_<Plural>.
	TFName, Plural string
	// Path is the API path segment.
	Path        string
	Label       string
	Description string
	Attrs       []*Attr
	Conditions  []Condition
	// Hidden are top-level x-secret fields that are readOnly: names of
	// entries in the node's secret store. They never reach Terraform; an
	// update sends the mask so that Testudo keeps them.
	Hidden []string
	// CreateKeys is KindConfig.CreateKeys.
	CreateKeys string
	// CreateKeysBy is KindConfig.CreateKeysBy.
	CreateKeysBy []CreateKeysCase
	// DataSourceOnly is KindConfig.DataSourceOnly.
	DataSourceOnly bool
}

// Type is the Terraform type of an attribute.
type Type string

// The attribute types; they match valueType in the provider package.
const (
	TString     Type = "tString"
	TInt64      Type = "tInt64"
	TFloat64    Type = "tFloat64"
	TBool       Type = "tBool"
	TJSON       Type = "tJSON"
	TList       Type = "tList"
	TSet        Type = "tSet"
	TMap        Type = "tMap"
	TObject     Type = "tObject"
	TListObject Type = "tListObject"
)

// Attr is one attribute.
type Attr struct {
	Name, JSON  string
	Type        Type
	Elem        Type
	Attrs       []*Attr
	Required    bool
	Optional    bool
	Computed    bool
	ReadOnly    bool
	Sensitive   bool
	WriteOnly   bool
	VersionAttr string
	WOVersion   bool
	// SetPath: the write-only value is sent in a create body and, on
	// update, by a PUT to this path ({id} for the object's id). SetMethod
	// is its method (PUT when empty); SetOnCreate sends the value by
	// SetPath after a create instead of in its body.
	SetPath     string
	SetMethod   string
	SetOnCreate bool
	DateTime    bool
	// KeysOnly: a write-only secret sent only in a pre-create call.
	KeysOnly bool
	// Replace: "always" (RequiresReplace) or "configured"
	// (RequiresReplaceIfConfigured).
	Replace string
	// UseStateForUnknown: the value never changes once set.
	UseStateForUnknown bool
	// Default is a Go expression for the attribute's Default.
	Default     string
	Description string
	// Validators are Go expressions; ElemValidators apply to list, set and
	// map elements.
	Validators     []string
	ElemValidators []string
}

// Condition is a conditional rule as a config validator.
type Condition struct {
	Kind string // requiredIf, requiredWith, requiredWithout, excludedWith
	// Target is a Go path.Expression; Other the sibling attribute's name.
	Target string
	Other  string
	Values []string
}

// Load reads the OpenAPI document and builds the selected kinds.
func Load(schemaPath string, kinds *KindsFile) ([]*Kind, error) {
	b, err := os.ReadFile(schemaPath)
	if err != nil {
		return nil, err
	}
	var doc openAPI
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", schemaPath, err)
	}

	byKind := map[string]string{}
	for name, s := range doc.Components.Schemas {
		if s.XKind != "" {
			byKind[s.XKind] = name
		}
	}
	tfNames := map[string]string{}
	for _, kc := range kinds.Kinds {
		tfNames[kc.Kind] = firstNonEmpty(kc.Name, kc.Kind)
	}

	var out []*Kind
	for _, kc := range kinds.Kinds {
		schemaName, ok := byKind[kc.Kind]
		if !ok {
			return nil, fmt.Errorf("kind %s: no schema has x-kind %q", kc.Kind, kc.Kind)
		}
		seg, err := pathSegment(&doc, schemaName)
		if err != nil {
			return nil, fmt.Errorf("kind %s: %w", kc.Kind, err)
		}
		if kc.DataSourceOnly && (kc.CreateKeys != "" || len(kc.Computed) > 0 || len(kc.CreateKeysBy) > 0 ||
			len(kc.OptionalComputed) > 0 || len(kc.ReplaceOn) > 0 || kc.WriteOnlyValue != nil) {
			return nil, fmt.Errorf("kind %s: data_source_only has no resource, so create_keys, computed, create_keys_by, optional_computed, replace_on and write_only_value do not apply", kc.Kind)
		}
		s := doc.Components.Schemas[schemaName]
		b := &builder{kind: kc, schema: s, tfNames: tfNames, matches: map[string]bool{}, used: map[string]bool{}, computed: map[string]bool{},
			optComputed: map[string]bool{}, replace: map[string]bool{}}
		for _, c := range kc.OptionalComputed {
			b.optComputed[c] = true
		}
		for _, c := range kc.ReplaceOn {
			b.replace[c] = true
		}
		for _, m := range kc.Matches {
			b.matches[m] = true
		}
		for _, c := range kc.Computed {
			b.computed[c] = true
		}
		k := &Kind{
			XKind:          kc.Kind,
			Schema:         schemaName,
			TFName:         tfNames[kc.Kind],
			Plural:         firstNonEmpty(kc.Plural, strings.ReplaceAll(seg, "-", "_")),
			Path:           seg,
			Label:          strings.ReplaceAll(kc.Kind, "_", " "),
			Description:    firstNonEmpty(s.Description, s.Title),
			DataSourceOnly: kc.DataSourceOnly,
		}
		if k.Plural == k.TFName {
			return nil, fmt.Errorf("kind %s: the list data source would be named like the single one; set plural in kinds.yaml", kc.Kind)
		}
		k.Attrs, err = b.attrs(s, "", true, false, "path.MatchRoot")
		if err != nil {
			return nil, fmt.Errorf("kind %s (%s): %w", kc.Kind, schemaName, err)
		}
		for _, m := range kc.Matches {
			if !b.used[m] {
				return nil, fmt.Errorf("kind %s: matches lists %q, which is not an array field of %s", kc.Kind, m, schemaName)
			}
		}
		for _, c := range kc.OptionalComputed {
			if !b.used["optcomputed:"+c] {
				return nil, fmt.Errorf("kind %s: optional_computed lists %q, which is not a writable top-level field of %s", kc.Kind, c, schemaName)
			}
		}
		for _, c := range kc.ReplaceOn {
			if !b.used["replace:"+c] {
				return nil, fmt.Errorf("kind %s: replace_on lists %q, which is not a top-level field of %s", kc.Kind, c, schemaName)
			}
		}
		if len(kc.CreateKeysBy) > 0 {
			attrs, err := checkCreateKeysBy(&doc, s, kc, k)
			if err != nil {
				return nil, fmt.Errorf("kind %s: create_keys_by: %w", kc.Kind, err)
			}
			k.Attrs = append(k.Attrs, attrs...)
			sort.SliceStable(k.Attrs, func(i, j int) bool { return k.Attrs[i].Name < k.Attrs[j].Name })
			k.CreateKeysBy = kc.CreateKeysBy
		}
		for _, c := range kc.Computed {
			if !b.used["computed:"+c] {
				return nil, fmt.Errorf("kind %s: computed lists %q, which is not a top-level field of %s", kc.Kind, c, schemaName)
			}
		}
		k.Hidden = b.hidden
		if wv := kc.WriteOnlyValue; wv != nil {
			attrs, err := writeOnlyValueAttrs(&doc, s, wv)
			if err != nil {
				return nil, fmt.Errorf("kind %s: write_only_value: %w", kc.Kind, err)
			}
			k.Attrs = append(k.Attrs, attrs...)
			sort.SliceStable(k.Attrs, func(i, j int) bool { return k.Attrs[i].Name < k.Attrs[j].Name })
		}
		if kc.CreateKeys != "" {
			if err := checkCreateKeys(&doc, kc, k); err != nil {
				return nil, fmt.Errorf("kind %s: %w", kc.Kind, err)
			}
			k.CreateKeys = kc.CreateKeys
		} else if len(kc.Computed) > 0 {
			return nil, fmt.Errorf("kind %s: computed needs create_keys, which supplies the values", kc.Kind)
		}
		k.Conditions = b.conditions
		out = append(out, k)
	}
	return out, nil
}

// writeOnlyValueAttrs makes <field>_wo and <field>_wo_version for a secret
// the API takes outside the schema.
func writeOnlyValueAttrs(doc *openAPI, s *schemaNode, wv *WriteOnlyValue) ([]*Attr, error) {
	if wv.Field == "" || wv.Set == "" {
		return nil, errors.New("needs field and set")
	}
	if _, ok := s.Properties[wv.Field]; ok {
		return nil, fmt.Errorf("%q is in the schema; describe it there instead", wv.Field)
	}
	ops, ok := doc.Paths["/api/v1/"+strings.Trim(wv.Set, "/")]
	if !ok {
		return nil, fmt.Errorf("set: no path /api/v1/%s", wv.Set)
	}
	method := strings.ToUpper(firstNonEmpty(wv.Method, "PUT"))
	if method != "PUT" && method != "POST" {
		return nil, fmt.Errorf("method %q: PUT or POST", wv.Method)
	}
	if _, ok := ops[strings.ToLower(method)]; !ok {
		return nil, fmt.Errorf("set: /api/v1/%s has no %s", wv.Set, method)
	}
	switch wv.OnCreate {
	case "", "body", "set":
	default:
		return nil, fmt.Errorf("on_create %q: body or set", wv.OnCreate)
	}
	ver := &Attr{Name: wv.Field + "_wo_version", JSON: wv.Field, Type: TInt64, Optional: true, WOVersion: true,
		Description: fmt.Sprintf("Change this number to send a new `%s_wo` on update.", wv.Field)}
	a := &Attr{Name: wv.Field + "_wo", JSON: wv.Field, Type: TString, Optional: true, WriteOnly: true, Sensitive: true,
		VersionAttr: ver.Name, SetPath: strings.Trim(wv.Set, "/"), SetOnCreate: wv.OnCreate == "set",
		Description: strings.TrimSpace(wv.Description + fmt.Sprintf(" Write-only: never stored in state (Terraform 1.11 or later). Testudo keeps it in the node's secret store; change `%s` to send a new one.", ver.Name))}
	if method != "PUT" {
		a.SetMethod = method
	}
	return []*Attr{a, ver}, nil
}

// checkCreateKeysBy checks the conditional pre-create calls and makes the
// write-only attributes of their secrets. Each call's answer may only hold
// fields of the object; the runtime fills in only hidden, computed and
// unset ones, so a configured value always wins.
func checkCreateKeysBy(doc *openAPI, s *schemaNode, kc KindConfig, k *Kind) ([]*Attr, error) {
	allowed := map[string]bool{}
	for _, h := range k.Hidden {
		allowed[h] = true
	}
	for _, f := range append(append([]string{}, kc.Computed...), kc.OptionalComputed...) {
		allowed[f] = true
	}
	for n, p := range s.Properties {
		if p.ReadOnly {
			allowed[n] = true
		}
	}
	var out []*Attr
	secrets := map[string]bool{}
	for i, c := range kc.CreateKeysBy {
		where := fmt.Sprintf("case %d (%s)", i+1, c.Path)
		if c.Path == "" {
			return nil, fmt.Errorf("%s: needs a path", where)
		}
		for f := range c.When {
			if _, ok := s.Properties[f]; !ok {
				return nil, fmt.Errorf("%s: when names %q, which is not a field", where, f)
			}
		}
		for _, f := range c.Body {
			if _, ok := s.Properties[f]; !ok {
				return nil, fmt.Errorf("%s: body names %q, which is not a field", where, f)
			}
		}
		ops, ok := doc.Paths["/api/v1/"+strings.Trim(c.Path, "/")]
		if !ok {
			return nil, fmt.Errorf("%s: no path /api/v1/%s", where, c.Path)
		}
		raw, ok := ops["post"]
		if !ok {
			return nil, fmt.Errorf("%s: /api/v1/%s has no POST", where, c.Path)
		}
		var op struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		}
		if err := json.Unmarshal(raw, &op); err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		sent := map[string]bool{}
		for f := range c.When {
			sent[f] = true
		}
		for _, f := range c.Body {
			sent[f] = true
		}
		var fields []string
		for code, r := range op.Responses {
			if !strings.HasPrefix(code, "2") {
				continue
			}
			for _, ct := range r.Content {
				for f := range ct.Schema.Properties {
					fields = append(fields, f)
				}
			}
		}
		if len(fields) == 0 {
			return nil, fmt.Errorf("%s: answers no fields", where)
		}
		sort.Strings(fields)
		// A field of the object is fine: the runtime lets what the user
		// configured win, and fills in only hidden, computed and unset
		// fields. Anything else (a private key, say) would reach the create
		// request unseen, so it stops generation.
		for _, f := range fields {
			if _, field := s.Properties[f]; !field && !allowed[f] && !sent[f] {
				return nil, fmt.Errorf("%s: answers %q, which is not a field of the object", where, f)
			}
		}
		if sec := c.Secret; sec != nil && !secrets[sec.Field] {
			if _, ok := s.Properties[sec.Field]; ok {
				return nil, fmt.Errorf("%s: secret %q is in the schema", where, sec.Field)
			}
			secrets[sec.Field] = true
			a := &Attr{Name: sec.Field + "_wo", JSON: sec.Field, Type: TString, Optional: true, WriteOnly: true, Sensitive: true, KeysOnly: true,
				Description: strings.TrimSpace(sec.Description + " Write-only: never stored in state (Terraform 1.11 or later); sent to " +
					"`POST /api/v1/" + c.Path + "` when the object is created. Testudo keeps it in the node's secret store.")}
			out = append(out, a)
			if sec.Rotate {
				ver := &Attr{Name: sec.Field + "_wo_version", JSON: sec.Field, Type: TInt64, Optional: true, WOVersion: true,
					Description: fmt.Sprintf("Change this number to send a new `%s_wo` on update.", sec.Field)}
				a.VersionAttr = ver.Name
				a.Description += fmt.Sprintf(" Change `%s` to send a new one.", ver.Name)
				out = append(out, ver)
			}
		}
	}
	return out, nil
}

// checkCreateKeys checks that kinds.yaml's create_keys names a POST path
// whose answer holds only hidden and computed fields of the kind, so that
// nothing it returns can reach state by another way.
func checkCreateKeys(doc *openAPI, kc KindConfig, k *Kind) error {
	ops, ok := doc.Paths["/api/v1/"+strings.Trim(kc.CreateKeys, "/")]
	if !ok {
		return fmt.Errorf("create_keys: no path /api/v1/%s", kc.CreateKeys)
	}
	raw, ok := ops["post"]
	if !ok {
		return fmt.Errorf("create_keys: /api/v1/%s has no POST", kc.CreateKeys)
	}
	var op struct {
		Responses map[string]struct {
			Content map[string]struct {
				Schema struct {
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	}
	if err := json.Unmarshal(raw, &op); err != nil {
		return fmt.Errorf("create_keys: %w", err)
	}
	allowed := map[string]bool{}
	for _, h := range k.Hidden {
		allowed[h] = true
	}
	for _, c := range kc.Computed {
		allowed[c] = true
	}
	var fields []string
	for code, r := range op.Responses {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		for _, c := range r.Content {
			for f := range c.Schema.Properties {
				fields = append(fields, f)
			}
		}
	}
	if len(fields) == 0 {
		return fmt.Errorf("create_keys: /api/v1/%s answers no fields", kc.CreateKeys)
	}
	sort.Strings(fields)
	for _, f := range fields {
		if !allowed[f] {
			return fmt.Errorf("create_keys: /api/v1/%s answers %q, which is neither a hidden secret nor listed under computed", kc.CreateKeys, f)
		}
	}
	return nil
}

// pathSegment finds /api/v1/<segment>/{id} whose GET answers the schema.
func pathSegment(doc *openAPI, schemaName string) (string, error) {
	want := `"#/components/schemas/` + schemaName + `"`
	var found []string
	for p, ops := range doc.Paths {
		rest, ok := strings.CutPrefix(p, "/api/v1/")
		if !ok || !strings.HasSuffix(rest, "/{id}") || strings.Count(rest, "/") != 1 {
			continue
		}
		get, ok := ops["get"]
		if !ok || !strings.Contains(string(get), want) {
			continue
		}
		if _, ok := ops["put"]; !ok {
			continue
		}
		found = append(found, strings.TrimSuffix(rest, "/{id}"))
	}
	if len(found) != 1 {
		return "", fmt.Errorf("want one /api/v1/<kinds>/{id} path with GET and PUT for %s, found %v", schemaName, found)
	}
	return found[0], nil
}

type builder struct {
	kind       KindConfig
	schema     *schemaNode
	tfNames    map[string]string
	conditions []Condition
	// matches are the fields kinds.yaml lists under matches; used records
	// which of them the schema had.
	matches, used map[string]bool
	// computed are the fields kinds.yaml lists under computed;
	// optComputed under optional_computed; replace under replace_on.
	computed, optComputed, replace map[string]bool
	hidden                         []string
}

// setReplace marks a top-level attribute listed under replace_on: replace
// when it changes; for one Testudo may fill in, only when configured.
func (b *builder) setReplace(a *Attr, jsonName string) {
	if !b.replace[jsonName] {
		return
	}
	b.used["replace:"+jsonName] = true
	a.Replace = "always"
	if a.Computed {
		a.Replace = "configured"
	}
}

// matchAttrs are the attributes of one Match entry.
func (b *builder) matchAttrs(items *schemaNode) []*Attr {
	ref := &Attr{Name: "ref", JSON: "ref", Type: TString, Optional: true,
		Description: "The object the entry names. " + b.refText(items.XRef)}
	ref.Validators = stringValidators(&schemaNode{Pattern: items.Pattern})
	literal := &Attr{Name: "literal", JSON: "literal", Type: TString, Optional: true,
		Description: "A value typed in instead of an object: an address or a network in CIDR form, or for services a port or a port range such as `8000-8100`."}
	negate := &Attr{Name: "negate", JSON: "negate", Type: TBool, Optional: true,
		Description: "Matches everything but this entry. Services cannot be negated."}
	return []*Attr{literal, negate, ref}
}

// reservedNames are attribute names Terraform does not allow at the root.
var reservedNames = map[string]bool{
	"connection": true, "count": true, "depends_on": true, "for_each": true,
	"lifecycle": true, "provider": true, "provisioner": true, "timeouts": true,
}

// attrs builds the attributes of an object schema. prefix is the dotted
// API path of the object; pathExpr builds the Go path.Expression to it.
func (b *builder) attrs(s *schemaNode, prefix string, top, readOnly bool, pathExpr string) ([]*Attr, error) {
	required := map[string]bool{}
	for _, r := range s.Required {
		required[r] = true
	}
	names := make([]string, 0, len(s.Properties))
	for n := range s.Properties {
		names = append(names, n)
	}
	sort.Strings(names)

	tfName := map[string]string{}
	for _, n := range names {
		tfName[n] = n
		if r, ok := b.kind.Rename[prefix+n]; ok {
			tfName[n] = r
		}
		if top && reservedNames[tfName[n]] {
			return nil, fmt.Errorf("%s: %q is reserved by Terraform; add a rename in kinds.yaml", prefix+n, tfName[n])
		}
	}

	var out []*Attr
	for _, n := range names {
		p := s.Properties[n]
		where := prefix + n
		if err := checkKeys(p, where); err != nil {
			return nil, err
		}
		a, err := b.attr(p, n, tfName[n], where, top, readOnly || p.ReadOnly, required[n], pathExpr)
		if err != nil {
			return nil, err
		}
		out = append(out, a...)
		if len(a) == 0 {
			continue
		}

		for _, c := range []struct{ kind, val string }{
			{"requiredIf", p.XRequiredIf}, {"requiredWith", p.XRequiredWith},
			{"requiredWithout", p.XRequiredWithout}, {"excludedWith", p.XExcludedWith},
		} {
			if c.val == "" {
				continue
			}
			fields := strings.Fields(c.val)
			other, ok := goFieldToJSON(fields[0], names)
			if !ok {
				return nil, fmt.Errorf("%s: %s names field %q, which matches no sibling of %v", where, c.kind, fields[0], names)
			}
			if c.kind == "requiredIf" && len(fields) < 2 {
				return nil, fmt.Errorf("%s: x-required-if %q has no value", where, c.val)
			}
			target := a[0].Name
			b.conditions = append(b.conditions, Condition{
				Kind:   c.kind,
				Target: fmt.Sprintf("%s(%q)", pathExpr, target),
				Other:  tfName[other],
				Values: fields[1:],
			})
		}
	}
	return out, nil
}

func checkKeys(p *schemaNode, where string) error {
	var unknown []string
	for k := range p.raw {
		if !knownKeys[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("%s: unsupported schema keywords %v (the generator would drop them; teach it first)", where, unknown)
	}
	return nil
}

// goFieldToJSON resolves a Go field name (as x-required-if and friends
// carry it: SummaryMailTo, IdPMetadataURL) to a sibling's JSON name by
// comparing them without case and underscores.
func goFieldToJSON(goName string, siblings []string) (string, bool) {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
	var match []string
	for _, s := range siblings {
		if norm(s) == norm(goName) {
			match = append(match, s)
		}
	}
	if len(match) != 1 {
		return "", false
	}
	return match[0], true
}

func (b *builder) attr(p *schemaNode, jsonName, name, where string, top, readOnly, required bool, pathExpr string) ([]*Attr, error) {
	a := &Attr{Name: name, JSON: jsonName, ReadOnly: readOnly, Description: describe(p)}

	switch t := p.typeName(); t {
	case "string":
		a.Type = TString
		if p.Format == "date-time" {
			a.DateTime = true
		}
	case "integer":
		a.Type = TInt64
	case "number":
		a.Type = TFloat64
	case "boolean":
		a.Type = TBool
	case "object":
		add, err := p.additional()
		if err != nil {
			return nil, fmt.Errorf("%s: additionalProperties: %w", where, err)
		}
		switch {
		case len(p.Properties) > 0:
			a.Type = TObject
			inner, err := b.attrs(p, where+".", false, readOnly, pathExpr+"("+fmt.Sprintf("%q", name)+").AtName")
			if err != nil {
				return nil, err
			}
			a.Attrs = inner
		case add != nil:
			et, err := primitive(add, where+"{}")
			if err != nil {
				return nil, err
			}
			a.Type, a.Elem = TMap, et
			a.ElemValidators = b.primitiveValidators(add, et)
		default:
			// A free-form object (overrides[].values): JSON text.
			a.Type = TJSON
			a.Description += " A JSON object; use `jsonencode()`."
		}
	case "array":
		if p.Items == nil {
			return nil, fmt.Errorf("%s: array without items", where)
		}
		if err := checkKeys(p.Items, where+"[]"); err != nil {
			return nil, err
		}
		if b.matches[where] {
			if p.Items.typeName() != "string" || p.Items.XRef == "" {
				return nil, fmt.Errorf("%s: listed under matches in kinds.yaml, but the schema no longer describes it as references (items: %v); remove it from matches", where, p.Items.Type)
			}
			b.used[where] = true
			a.Type = TListObject
			a.Attrs = b.matchAttrs(p.Items)
			a.Description += " Each entry names an object (`ref`) or a value typed in (`literal`); `negate` matches everything but the entry."
			break
		}
		switch p.Items.typeName() {
		case "object":
			if len(p.Items.Properties) == 0 {
				return nil, fmt.Errorf("%s: array of free-form objects is not supported", where)
			}
			a.Type = TListObject
			inner, err := b.attrs(p.Items, where+"[].", false, readOnly, pathExpr+"("+fmt.Sprintf("%q", name)+").AtAnyListIndex().AtName")
			if err != nil {
				return nil, err
			}
			a.Attrs = inner
		default:
			et, err := primitive(p.Items, where+"[]")
			if err != nil {
				return nil, err
			}
			a.Elem = et
			a.Type = TList
			if p.Items.XRef != "" {
				// References are a set: their order means nothing.
				a.Type = TSet
				a.Description += " " + b.refText(p.Items.XRef)
			}
			a.ElemValidators = b.primitiveValidators(p.Items, et)
		}
	default:
		return nil, fmt.Errorf("%s: unsupported type %v", where, p.Type)
	}
	if p.XRef != "" && a.Type == TString {
		a.Description += " " + b.refText(p.XRef)
	}

	if top && b.optComputed[jsonName] && !readOnly {
		b.used["optcomputed:"+jsonName] = true
		a.Optional, a.Computed, a.UseStateForUnknown = true, true, true
		a.Description += " Set by Testudo when left out."
		a.Validators = append(a.Validators, b.validators(p, a)...)
		b.setReplace(a, jsonName)
		return []*Attr{a}, nil
	}
	if top && b.computed[jsonName] {
		// Supplied by create_keys, not by the user.
		b.used["computed:"+jsonName] = true
		a.Computed, a.UseStateForUnknown = true, true
		a.Description += " Set by Testudo when the object is created."
		return []*Attr{a}, nil
	}
	switch {
	case readOnly:
		a.Computed = true
		if top && (jsonName == "id" || strings.HasPrefix(jsonName, "created_")) {
			a.UseStateForUnknown = true
		}
	case top && jsonName == "scope" && len(b.schema.XScopes) > 0:
		a.Validators = append(a.Validators, scopeValidator(b.schema.XScopes))
		if contains(b.schema.XScopes, "global") {
			a.Optional, a.Computed = true, true
			a.Default = `stringdefault.StaticString("global")`
			a.Description += " Defaults to `global`."
		} else {
			a.Required = true
		}
		a.Description += " Allowed here: " + strings.Join(quoteAll(b.schema.XScopes), ", ") + "."
	case p.Default != nil:
		a.Optional, a.Computed = true, true
		d, err := defaultExpr(a.Type, p.Default)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		a.Default = d
	case required:
		a.Required = true
	default:
		a.Optional = true
	}
	if !readOnly {
		a.Validators = append(a.Validators, b.validators(p, a)...)
	}
	if top {
		b.setReplace(a, jsonName)
	}

	if p.XSecret && readOnly {
		// The name of an entry in the node's secret store (key_ref,
		// preshared_ref) or a secret the server holds: it never reaches
		// Terraform. Updates send the mask, so Testudo keeps it.
		if !top || a.Type != TString {
			return nil, fmt.Errorf("%s: a read-only x-secret is supported only as a top-level string", where)
		}
		b.hidden = append(b.hidden, jsonName)
		return nil, nil
	}
	if p.XSecret {
		if a.Type != TString {
			return nil, fmt.Errorf("%s: x-secret on a %s attribute is not supported", where, a.Type)
		}
		// Write-only: sent, never stored. <field>_wo_version tells
		// Terraform when to send a new value.
		ver := &Attr{
			Name: name + "_wo_version", JSON: jsonName, Type: TInt64, Optional: true, WOVersion: true,
			Description: fmt.Sprintf("Change this number to send a new `%s_wo` on update.", name),
		}
		a.Name = name + "_wo"
		a.WriteOnly, a.Sensitive, a.VersionAttr = true, true, ver.Name
		a.Description += fmt.Sprintf(" Write-only: never stored in state (Terraform 1.11 or later). Change `%s` to send a new value.", ver.Name)
		return []*Attr{a, ver}, nil
	}
	if p.XSensitive == "secret" {
		a.Sensitive = true
	}
	return []*Attr{a}, nil
}

func primitive(s *schemaNode, where string) (Type, error) {
	switch s.typeName() {
	case "string":
		return TString, nil
	case "integer":
		return TInt64, nil
	case "number":
		return TFloat64, nil
	case "boolean":
		return TBool, nil
	}
	return "", fmt.Errorf("%s: unsupported element type %v", where, s.Type)
}

func (b *builder) refText(ref string) string {
	var names []string
	for _, k := range strings.Split(ref, "|") {
		names = append(names, "`testudo_"+firstNonEmpty(b.tfNames[k], k)+"`")
	}
	if len(names) == 1 {
		return "The id of a " + names[0] + "."
	}
	return "Ids of " + strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1] + " objects."
}

func describe(p *schemaNode) string {
	d := strings.TrimSpace(firstNonEmpty(p.Description, p.Title))
	if d != "" && !strings.HasSuffix(d, ".") {
		d += "."
	}
	if len(p.Enum) > 0 {
		d += " One of " + strings.Join(quoteAll(enumStrings(p.Enum)), ", ") + "."
	}
	if p.XUnit != "" && p.XUnit != "count" {
		d += " Unit: " + p.XUnit + "."
	}
	if p.XDatetime != "" {
		d += " Format: `" + p.XDatetime + "`."
	}
	return strings.TrimSpace(d)
}

// validators returns the Go validator expressions for a property.
func (b *builder) validators(p *schemaNode, a *Attr) []string {
	switch a.Type {
	case TString:
		return stringValidators(p)
	case TInt64:
		return numberValidators(p, "int64validator", true)
	case TFloat64:
		return numberValidators(p, "float64validator", false)
	case TList, TSet, TListObject:
		pkg := map[Type]string{TList: "listvalidator", TSet: "setvalidator", TListObject: "listvalidator"}[a.Type]
		var out []string
		if p.MinItems != nil && *p.MinItems > 0 {
			out = append(out, fmt.Sprintf("%s.SizeAtLeast(%d)", pkg, *p.MinItems))
		}
		if p.MaxItems != nil {
			out = append(out, fmt.Sprintf("%s.SizeAtMost(%d)", pkg, *p.MaxItems))
		}
		if len(a.ElemValidators) > 0 {
			out = append(out, fmt.Sprintf("%s.%s(%s)", pkg, valuesAre(a.Elem), strings.Join(a.ElemValidators, ", ")))
		}
		return out
	case TMap:
		var out []string
		if p.MinProperties != nil && *p.MinProperties > 0 {
			out = append(out, fmt.Sprintf("mapvalidator.SizeAtLeast(%d)", *p.MinProperties))
		}
		if p.MaxProperties != nil {
			out = append(out, fmt.Sprintf("mapvalidator.SizeAtMost(%d)", *p.MaxProperties))
		}
		if len(a.ElemValidators) > 0 {
			out = append(out, fmt.Sprintf("mapvalidator.%s(%s)", valuesAre(a.Elem), strings.Join(a.ElemValidators, ", ")))
		}
		return out
	}
	return nil
}

func valuesAre(t Type) string {
	switch t {
	case TInt64:
		return "ValueInt64sAre"
	case TFloat64:
		return "ValueFloat64sAre"
	case TBool:
		return "ValueBoolsAre"
	}
	return "ValueStringsAre"
}

func (b *builder) primitiveValidators(s *schemaNode, t Type) []string {
	switch t {
	case TString:
		return stringValidators(s)
	case TInt64:
		return numberValidators(s, "int64validator", true)
	case TFloat64:
		return numberValidators(s, "float64validator", false)
	}
	return nil
}

func stringValidators(p *schemaNode) []string {
	var out []string
	if len(p.Enum) > 0 {
		out = append(out, "stringvalidator.OneOf("+strings.Join(goQuoteAll(enumStrings(p.Enum)), ", ")+")")
	} else if p.MinLength != nil && *p.MinLength > 0 {
		out = append(out, fmt.Sprintf("stringvalidator.LengthAtLeast(%d)", *p.MinLength))
	}
	if p.MaxLength != nil {
		out = append(out, fmt.Sprintf("stringvalidator.LengthAtMost(%d)", *p.MaxLength))
	}
	if p.Pattern != "" {
		out = append(out, fmt.Sprintf("stringvalidator.RegexMatches(regexp.MustCompile(%s), %s)", goRaw(p.Pattern), fmt.Sprintf("%q", "must match "+p.Pattern)))
	}
	if p.Not != nil && p.Not.Const != nil {
		out = append(out, fmt.Sprintf("stringvalidator.NoneOf(%q)", fmt.Sprint(p.Not.Const)))
	}
	return out
}

func numberValidators(p *schemaNode, pkg string, integer bool) []string {
	num := func(f float64) string {
		if integer {
			return fmt.Sprintf("%d", int64(f))
		}
		return fmt.Sprintf("%v", f)
	}
	var out []string
	if p.Minimum != nil {
		out = append(out, fmt.Sprintf("%s.AtLeast(%s)", pkg, num(*p.Minimum)))
	}
	if p.Maximum != nil {
		out = append(out, fmt.Sprintf("%s.AtMost(%s)", pkg, num(*p.Maximum)))
	}
	return out
}

// scopeValidator limits scope to what x-scopes allows.
func scopeValidator(scopes []string) string {
	var alts []string
	for _, s := range scopes {
		switch s {
		case "global":
			alts = append(alts, "global")
		default:
			alts = append(alts, regexp.QuoteMeta(s)+":[0-9a-f-]{36}")
		}
	}
	re := "^(" + strings.Join(alts, "|") + ")$"
	return fmt.Sprintf("stringvalidator.RegexMatches(regexp.MustCompile(%s), %q)", goRaw(re), "must be one of the scopes this kind allows: "+strings.Join(scopes, ", "))
}

func defaultExpr(t Type, v any) (string, error) {
	switch t {
	case TString:
		return fmt.Sprintf("stringdefault.StaticString(%q)", fmt.Sprint(v)), nil
	case TBool:
		b, ok := v.(bool)
		if !ok {
			return "", fmt.Errorf("default %v is not a boolean", v)
		}
		return fmt.Sprintf("booldefault.StaticBool(%t)", b), nil
	case TInt64:
		f, ok := v.(float64)
		if !ok {
			return "", fmt.Errorf("default %v is not a number", v)
		}
		return fmt.Sprintf("int64default.StaticInt64(%d)", int64(f)), nil
	}
	return "", fmt.Errorf("defaults for %s attributes are not supported", t)
}

func enumStrings(vs []any) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = fmt.Sprint(v)
	}
	return out
}

func quoteAll(vs []string) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = "`" + v + "`"
	}
	return out
}

func goQuoteAll(vs []string) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = fmt.Sprintf("%q", v)
	}
	return out
}

// goRaw renders s as a Go raw string literal when it can, else quoted.
func goRaw(s string) string {
	if strings.Contains(s, "`") {
		return fmt.Sprintf("%q", s)
	}
	return "`" + s + "`"
}

func contains(vs []string, s string) bool {
	for _, v := range vs {
		if v == s {
			return true
		}
	}
	return false
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
