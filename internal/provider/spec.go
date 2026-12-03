// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

// kindSpec describes one model kind for the generic resource and data
// source code. The generator writes one per kind (zz_generated_<kind>.go);
// the schema and the conversion between Terraform values and API objects
// both follow it.
type kindSpec struct {
	// TypeName is the Terraform name without the provider prefix (zone).
	TypeName string
	// PluralName names the list data source (zones).
	PluralName string
	// Path is the API path segment (zones, filter-rules).
	Path string
	// Label is a human name for messages (zone, filter rule).
	Label string
	// Attrs are the object's attributes, in schema order.
	Attrs []*attrSpec
	// Hidden are API fields that never reach Terraform: names of entries
	// in the node's secret store. An update sends the mask for them, so
	// Testudo keeps what it holds.
	Hidden []string
	// CreateKeys is an API path below /api/v1 to POST to before a create;
	// the fields of its answer go into the create request.
	CreateKeys string
	// CreateKeysBy are pre-create calls chosen by the plan's values.
	CreateKeysBy []createKeysCase
}

// createKeysCase is a pre-create call made when the plan's fields have the
// values in When: Body fields of the request (and the write-only secret of
// SecretAttr as Secret) go to Path, and the answer into the create request.
type createKeysCase struct {
	When       map[string]string
	Path       string
	Body       []string
	Secret     string
	SecretAttr string
	// VersionAttr: when it changes, an update makes the call again and
	// sends the new hidden fields instead of the mask.
	VersionAttr string
}

// valueType is the Terraform type of an attribute.
type valueType int

const (
	tString valueType = iota + 1
	tInt64
	tFloat64
	tBool
	// tJSON is a free-form object, held as a JSON string.
	tJSON
	tList
	tSet
	tMap
	// tObject is a nested object (SingleNestedAttribute).
	tObject
	// tListObject is a list of nested objects (ListNestedAttribute).
	tListObject
)

// attrSpec describes one attribute.
type attrSpec struct {
	// Name is the Terraform attribute name; JSON the API field. They differ
	// for write-only attributes (<field>_wo).
	Name string
	JSON string
	Type valueType
	// Elem is the element type of tList, tSet and tMap (a primitive).
	Elem valueType
	// Attrs are the attributes of tObject and tListObject.
	Attrs []*attrSpec

	// ReadOnly attributes are set by the server: never sent, always read.
	ReadOnly bool
	// Computed attributes take the server's value when the configuration
	// leaves them out (scope, with its default).
	Computed bool
	// WriteOnly attributes (x-secret) are sent but never stored in state.
	// VersionAttr names the sibling <field>_wo_version attribute whose
	// change sends a new value on update.
	WriteOnly   bool
	VersionAttr string
	// SetPath: a write-only value outside the schema (a credential's
	// value). It goes in the create body; on update it never goes in the
	// body but, when VersionAttr changed, by a PUT to this path ({id} for
	// the object's id).
	SetPath string
	// SetMethod is SetPath's method (PUT when empty). SetOnCreate sends the
	// value by SetPath right after a create, for kinds whose create body
	// does not take it (a user's password).
	SetMethod   string
	SetOnCreate bool
	// KeysOnly: a write-only secret sent only in a pre-create call
	// (createKeysCase), never in the object.
	KeysOnly bool
	// WOVersion marks a <field>_wo_version attribute: state only, never
	// sent.
	WOVersion bool
	// DateTime strings keep the configured spelling when the server sends
	// the same instant back in another form.
	DateTime bool
}

// sent reports whether the attribute goes into API requests.
func (a *attrSpec) sent() bool { return !a.ReadOnly && !a.WOVersion }

// stored reports whether the attribute's value comes from the API.
func (a *attrSpec) stored() bool { return !a.WriteOnly && !a.WOVersion }

// attr returns the attribute named name, or nil.
func attrNamed(attrs []*attrSpec, name string) *attrSpec {
	for _, a := range attrs {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// attrByJSON returns the stored attribute for API field json, or nil.
func attrByJSON(attrs []*attrSpec, json string) *attrSpec {
	for _, a := range attrs {
		if a.JSON == json && a.stored() {
			return a
		}
	}
	return nil
}
