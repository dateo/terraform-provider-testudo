// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// privateVersionKey holds the object's version (from its ETag) in private
// state, for If-Match.
const privateVersionKey = "version"

// defaultWriteTimeout bounds a write, including waiting for another actor's
// pending change, unless the timeouts block says otherwise.
const defaultWriteTimeout = 10 * time.Minute

// objectResource is the resource for one model kind. Its behaviour is the
// same for every kind; kindSpec and the generated schema make the
// difference.
type objectResource struct {
	kind       *kindSpec
	schema     func(context.Context) schema.Schema
	validators func() []resource.ConfigValidator
	client     *client.Client
}

var (
	_ resource.ResourceWithConfigure        = (*objectResource)(nil)
	_ resource.ResourceWithImportState      = (*objectResource)(nil)
	_ resource.ResourceWithConfigValidators = (*objectResource)(nil)
)

func (r *objectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind.TypeName
}

func (r *objectResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.schema(ctx)
}

func (r *objectResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	if r.validators == nil {
		return nil
	}
	return r.validators()
}

func (r *objectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return
	}
	r.client = data.Client
}

func (r *objectResource) what(name string) string {
	if name == "" {
		return "testudo_" + r.kind.TypeName
	}
	return fmt.Sprintf("testudo_%s %q", r.kind.TypeName, name)
}

func (r *objectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, cancel, diags := writeContext(ctx, req.Plan, "create")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	obj, err := toAPI(r.kind.Attrs, apiInput{plan: req.Plan.Raw, config: req.Config.Raw})
	if err != nil {
		resp.Diagnostics.AddError("Building the request failed", err.Error())
		return
	}
	if r.kind.CreateKeys != "" {
		// Key material is made on the node (wg/tunnel-key): the secret
		// stays in its secret store, the answer carries the entry's name
		// and what may leave the node, such as the public key.
		keys, err := r.client.CreateKeys(ctx, r.kind.CreateKeys)
		if err != nil {
			resp.Diagnostics.Append(apiDiagnostics("create keys for", r.what(stringOf(obj["name"])), err, nil)...)
			return
		}
		for k, v := range keys {
			obj[k] = v
		}
	}
	if c, body, ok, err := keysCall(r.kind.CreateKeysBy, obj, req.Config.Raw); ok {
		if err != nil {
			resp.Diagnostics.AddError("Missing value", err.Error())
			return
		}
		// Key material from the node (pki/issue, pki/import): the secret part
		// stays in its secret store; the answer goes into the create request.
		keys, err := r.client.CreateKeysWith(ctx, c.Path, body)
		if err != nil {
			resp.Diagnostics.Append(apiDiagnostics("prepare", r.what(stringOf(obj["name"])), err, nil)...)
			return
		}
		// What the user configured wins: the answer fills in the rest (the
		// hidden key_ref, a chain_pem Testudo made, not_after).
		for k, v := range keys {
			if _, set := obj[k]; !set {
				obj[k] = v
			}
		}
	}
	// The id is chosen here, so that a create whose answer is lost can be
	// found again.
	id := uuid.NewString()
	name := stringOf(obj["name"])

	out, err := r.client.Write(ctx, client.Op{Type: client.OpCreate, Kind: r.kind.Path, ID: id, Object: obj})
	if err != nil {
		resp.Diagnostics.Append(apiDiagnostics("create", r.what(name), err, r.fieldPath)...)
		var ce *client.ConfirmError
		if errors.As(err, &ce) && !ce.RolledBack {
			// The object may exist now. Keep it in state (tainted), so the
			// next apply replaces it instead of creating a duplicate.
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
		}
		return
	}
	out, ok := r.setValues(ctx, &resp.Diagnostics, &resp.State, resp.Private, id, name, out, req.Plan.Raw, req.Config.Raw, tftypes.Value{})
	if !ok {
		return
	}
	resp.Diagnostics.Append(r.setState(ctx, &resp.State, resp.Private, out.Object, out.Version, req.Plan.Raw)...)
}

func (r *objectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	id, diags := stateID(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	obj, version, err := r.client.Objects(r.kind.Path).Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.Append(apiDiagnostics("read", r.what(id), err, nil)...)
		return
	}
	resp.Diagnostics.Append(r.setState(ctx, &resp.State, resp.Private, obj, version, req.State.Raw)...)
}

func (r *objectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, cancel, diags := writeContext(ctx, req.Plan, "update")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	id, diags := stateID(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	version, diags := readVersion(ctx, req.Private, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	obj, err := toAPI(r.kind.Attrs, apiInput{plan: req.Plan.Raw, config: req.Config.Raw, state: req.State.Raw})
	if err != nil {
		resp.Diagnostics.AddError("Building the request failed", err.Error())
		return
	}
	obj["id"] = id
	// Secrets Testudo holds (key_ref, preshared_ref) never reach
	// Terraform; the mask tells Testudo to keep them.
	for _, h := range r.kind.Hidden {
		obj[h] = secretMask
	}
	// A rotated secret (a new OIDC client secret): make the pre-create
	// call again and send the new hidden fields it answers.
	if c, body, ok, err := keysCall(r.kind.CreateKeysBy, obj, req.Config.Raw); ok && c.VersionAttr != "" && versionChanged(c.VersionAttr, req.Plan.Raw, req.State.Raw) {
		if err != nil {
			resp.Diagnostics.AddError("Missing value", err.Error())
			return
		}
		keys, err := r.client.CreateKeysWith(ctx, c.Path, body)
		if err != nil {
			resp.Diagnostics.Append(apiDiagnostics("prepare", r.what(stringOf(obj["name"])), err, nil)...)
			return
		}
		for _, h := range r.kind.Hidden {
			if v, ok := keys[h]; ok {
				obj[h] = v
			}
		}
	}

	out, err := r.client.Write(ctx, client.Op{Type: client.OpUpdate, Kind: r.kind.Path, ID: id, Object: obj, IfMatch: version})
	if err != nil {
		resp.Diagnostics.Append(apiDiagnostics("update", r.what(stringOf(obj["name"])), err, r.fieldPath)...)
		return
	}
	// A write-only value outside the schema (a credential's value) whose
	// version changed goes by its own call, confirmed like every write.
	out, ok := r.setValues(ctx, &resp.Diagnostics, &resp.State, resp.Private, id, stringOf(obj["name"]), out, req.Plan.Raw, req.Config.Raw, req.State.Raw)
	if !ok {
		return
	}
	resp.Diagnostics.Append(r.setState(ctx, &resp.State, resp.Private, out.Object, out.Version, req.Plan.Raw)...)
}

// setValues sends write-only values outside the schema (a credential's
// value, a user's password) by their SetPath: after a create for those
// with SetOnCreate, after an update when their version changed. It returns
// the outcome to put into state; ok is false when it failed, and then the
// object as written so far is in state already.
func (r *objectResource) setValues(ctx context.Context, diags *diag.Diagnostics, state *tfsdk.State, private privateSetter,
	id, name string, out *client.WriteOutcome, plan, config, prior tftypes.Value,
) (*client.WriteOutcome, bool) {
	sets, cleared, err := valuesToSet(r.kind.Attrs, plan, config, prior)
	if err != nil {
		diags.AddError("Building the request failed", err.Error())
		return out, false
	}
	for _, n := range cleared {
		diags.AddAttributeWarning(path.Root(n), "The value was not changed",
			"The version changed but the value is empty. Testudo cannot clear it and keeps the one it holds; set a new value to replace it.")
	}
	for _, sv := range sets {
		p := strings.ReplaceAll(sv.attr.SetPath, "{id}", url.PathEscape(id))
		o, err := r.client.Write(ctx, client.Op{Type: client.OpPut, Method: sv.attr.SetMethod, Kind: r.kind.Path, ID: id, Path: p,
			Object: client.Object{sv.attr.JSON: sv.value}})
		if err != nil {
			diags.Append(apiDiagnostics("set "+sv.attr.Name+" of", r.what(name), err, nil)...)
			// The object itself was written: keep that in state.
			diags.Append(r.setState(ctx, state, private, out.Object, out.Version, plan)...)
			return out, false
		}
		if o.Object != nil {
			out = o
		}
	}
	return out, true
}

func (r *objectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, cancel, diags := writeContext(ctx, req.State, "delete")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	id, diags := stateID(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	version, diags := readVersion(ctx, req.Private, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	var name string
	_ = req.State.GetAttribute(ctx, path.Root("name"), &name)

	_, err := r.client.Write(ctx, client.Op{Type: client.OpDelete, Kind: r.kind.Path, ID: id, IfMatch: version})
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.Append(apiDiagnostics("delete", r.what(name), err, nil)...)
	}
}

func (r *objectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := uuid.Parse(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Import %s by its id, a UUID; %q is not one.", r.what(""), req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// setState writes the object into state and its version into private state.
func (r *objectResource) setState(ctx context.Context, state *tfsdk.State, private privateSetter, obj client.Object, version client.Version, prior tftypes.Value) diag.Diagnostics {
	var diags diag.Diagnostics
	v, err := fromAPI(r.kind.Attrs, obj, prior, fromAPIOptions{})
	if err != nil {
		diags.AddError("Reading the API answer failed", err.Error())
		return diags
	}
	// The timeouts block is Terraform's alone: carry it over.
	v, err = mergeAttr(v, prior, "timeouts")
	if err != nil {
		diags.AddError("Reading the API answer failed", err.Error())
		return diags
	}
	state.Raw = v
	diags.Append(private.SetKey(ctx, privateVersionKey, []byte(strconv.FormatInt(int64(version), 10)))...)
	return diags
}

// fieldPath maps an API field from a 422 answer to an attribute path.
func (r *objectResource) fieldPath(field string) (path.Path, bool) {
	steps, ok := apiFieldSteps(r.kind.Attrs, field)
	if !ok {
		return path.Empty(), false
	}
	p := path.Root(steps[0].name)
	for i, s := range steps {
		if i > 0 {
			p = p.AtName(s.name)
		}
		if s.index >= 0 {
			p = p.AtListIndex(s.index)
		}
	}
	return p, true
}

type privateSetter interface {
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

type privateGetter interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}

// readVersion returns the version for If-Match: from private state, or from
// the version attribute in state written before private state held it.
func readVersion(ctx context.Context, private privateGetter, state tfsdk.State) (client.Version, diag.Diagnostics) {
	b, diags := private.GetKey(ctx, privateVersionKey)
	if diags.HasError() {
		return 0, diags
	}
	if len(b) > 0 {
		n, err := strconv.ParseInt(string(b), 10, 64)
		if err == nil && n > 0 {
			return client.Version(n), diags
		}
	}
	var n *big.Float
	if d := state.GetAttribute(ctx, path.Root("version"), &n); !d.HasError() && n != nil {
		if i, _ := n.Int64(); i > 0 {
			return client.Version(i), diags
		}
	}
	diags.AddError("Unknown object version", "The state holds no version for If-Match. Run terraform refresh and try again.")
	return 0, diags
}

func stateID(ctx context.Context, state tfsdk.State) (string, diag.Diagnostics) {
	var id string
	diags := state.GetAttribute(ctx, path.Root("id"), &id)
	if !diags.HasError() && id == "" {
		diags.AddError("Missing id", "The state holds no object id.")
	}
	return id, diags
}

// writeContext bounds a write by the resource's timeouts block.
func writeContext(ctx context.Context, src interface {
	GetAttribute(context.Context, path.Path, any) diag.Diagnostics
}, op string) (context.Context, context.CancelFunc, diag.Diagnostics) {
	var t timeouts.Value
	diags := src.GetAttribute(ctx, path.Root("timeouts"), &t)
	if diags.HasError() {
		return ctx, func() {}, diags
	}
	var (
		d  time.Duration
		d2 diag.Diagnostics
	)
	switch op {
	case "create":
		d, d2 = t.Create(ctx, defaultWriteTimeout)
	case "update":
		d, d2 = t.Update(ctx, defaultWriteTimeout)
	default:
		d, d2 = t.Delete(ctx, defaultWriteTimeout)
	}
	diags.Append(d2...)
	ctx, cancel := context.WithTimeout(ctx, d)
	return ctx, cancel, diags
}

// mergeAttr returns v with attribute name taken from prior (or null), in
// v's object type extended by that attribute.
func mergeAttr(v, prior tftypes.Value, name string) (tftypes.Value, error) {
	var vals map[string]tftypes.Value
	if err := v.As(&vals); err != nil {
		return tftypes.Value{}, err
	}
	pv, ok := priorAttr(prior, name)
	if !ok {
		return v, nil
	}
	vals[name] = pv
	typ, ok := v.Type().(tftypes.Object)
	if !ok {
		return tftypes.Value{}, errors.New("not an object")
	}
	types := make(map[string]tftypes.Type, len(typ.AttributeTypes)+1)
	for k, t := range typ.AttributeTypes {
		types[k] = t
	}
	types[name] = pv.Type()
	return tftypes.NewValue(tftypes.Object{AttributeTypes: types}, vals), nil
}

func priorAttr(prior tftypes.Value, name string) (tftypes.Value, bool) {
	typ, ok := prior.Type().(tftypes.Object)
	if !ok {
		return tftypes.Value{}, false
	}
	at, ok := typ.AttributeTypes[name]
	if !ok {
		return tftypes.Value{}, false
	}
	vals, _ := objectAttrs(prior)
	if v, ok := vals[name]; ok {
		return v, true
	}
	return tftypes.NewValue(at, nil), true
}
