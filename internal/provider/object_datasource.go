// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// dataAttrs are the attributes a data source shows: everything stored,
// without secrets.
func dataAttrs(attrs []*attrSpec) []*attrSpec {
	out := make([]*attrSpec, 0, len(attrs))
	for _, a := range attrs {
		if a.stored() {
			out = append(out, a)
		}
	}
	return out
}

func configureData(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) *client.Client {
	if req.ProviderData == nil {
		return nil
	}
	data, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return nil
	}
	return data.Client
}

// objectDataSource looks up one object by id or name.
type objectDataSource struct {
	kind   *kindSpec
	schema func(context.Context) schema.Schema
	client *client.Client
}

var (
	_ datasource.DataSourceWithConfigure        = (*objectDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*objectDataSource)(nil)
)

func (d *objectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.kind.TypeName
}

func (d *objectDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema(ctx)
}

func (d *objectDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func (d *objectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureData(req, resp)
}

func (d *objectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id, name *string
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("name"), &name)...)
	if resp.Diagnostics.HasError() {
		return
	}
	objs := d.client.Objects(d.kind.Path)
	var obj client.Object
	if id != nil {
		o, _, err := objs.Get(ctx, *id)
		if err != nil {
			resp.Diagnostics.Append(apiDiagnostics("read", fmt.Sprintf("%s %s", d.kind.Label, *id), err, nil)...)
			return
		}
		obj = o
	} else {
		all, err := objs.List(ctx, "")
		if err != nil {
			resp.Diagnostics.Append(apiDiagnostics("list", d.kind.Label+" objects", err, nil)...)
			return
		}
		var found []client.Object
		for _, o := range all {
			if stringOf(o["name"]) == *name {
				found = append(found, o)
			}
		}
		switch len(found) {
		case 0:
			resp.Diagnostics.AddError(fmt.Sprintf("No %s named %q", d.kind.Label, *name),
				"Testudo holds no such object, or the API token may not see it.")
			return
		case 1:
			obj = found[0]
		default:
			ids := make([]string, len(found))
			for i, o := range found {
				ids[i] = fmt.Sprintf("%s (scope %s)", stringOf(o["id"]), stringOf(o["scope"]))
			}
			resp.Diagnostics.AddError(fmt.Sprintf("%d %s objects are named %q", len(found), d.kind.Label, *name),
				"Names are unique per scope. Look the object up by id instead: "+strings.Join(ids, ", "))
			return
		}
	}
	v, err := fromAPI(dataAttrs(d.kind.Attrs), obj, tftypes.Value{}, fromAPIOptions{keepZero: true})
	if err != nil {
		resp.Diagnostics.AddError("Reading the API answer failed", err.Error())
		return
	}
	resp.State.Raw = v
}

// objectsDataSource lists the objects of a kind, optionally filtered.
type objectsDataSource struct {
	kind   *kindSpec
	schema func(context.Context) schema.Schema
	client *client.Client
}

var _ datasource.DataSourceWithConfigure = (*objectsDataSource)(nil)

func (d *objectsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.kind.PluralName
}

func (d *objectsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema(ctx)
}

func (d *objectsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureData(req, resp)
}

func (d *objectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var q *string
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("q"), &q)...)
	if resp.Diagnostics.HasError() {
		return
	}
	query := ""
	if q != nil {
		query = *q
	}
	all, err := d.client.Objects(d.kind.Path).List(ctx, query)
	if err != nil {
		resp.Diagnostics.Append(apiDiagnostics("list", d.kind.Label+" objects", err, nil)...)
		return
	}
	attrs := dataAttrs(d.kind.Attrs)
	itemType := objectType(attrs)
	items := make([]tftypes.Value, 0, len(all))
	for _, o := range all {
		v, err := fromAPI(attrs, o, tftypes.Value{}, fromAPIOptions{keepZero: true})
		if err != nil {
			resp.Diagnostics.AddError("Reading the API answer failed", err.Error())
			return
		}
		items = append(items, v)
	}
	qv := tftypes.NewValue(tftypes.String, nil)
	if q != nil {
		qv = tftypes.NewValue(tftypes.String, *q)
	}
	resp.State.Raw = tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"q":     tftypes.String,
		"items": tftypes.List{ElementType: itemType},
	}}, map[string]tftypes.Value{
		"q":     qv,
		"items": tftypes.NewValue(tftypes.List{ElementType: itemType}, items),
	})
}
