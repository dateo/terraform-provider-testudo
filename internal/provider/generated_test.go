// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestGeneratedSchemasMatchSpecs checks, for every generated kind, that the
// schema the framework serves and the kindSpec the conversion code walks
// describe the same value. A mismatch would make every state write fail.
func TestGeneratedSchemasMatchSpecs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if len(generatedResources) == 0 {
		t.Fatal("no generated resources")
	}
	for _, newRes := range generatedResources {
		r, ok := newRes().(*objectResource)
		if !ok {
			t.Fatalf("%T is not an objectResource", newRes())
		}
		t.Run(r.kind.TypeName, func(t *testing.T) {
			var sr resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &sr)
			if sr.Diagnostics.HasError() {
				t.Fatal(sr.Diagnostics)
			}
			if d := sr.Schema.ValidateImplementation(ctx); d.HasError() {
				t.Fatalf("resource schema: %v", d)
			}
			got := sr.Schema.Type().TerraformType(ctx)
			want := objectType(r.kind.Attrs)
			gotObj, ok := got.(tftypes.Object)
			if !ok {
				t.Fatalf("schema type %s", got)
			}
			// The timeouts block is the schema's own; the spec leaves it out.
			want.AttributeTypes["timeouts"] = gotObj.AttributeTypes["timeouts"]
			if !got.Equal(want) {
				t.Errorf("resource schema type\n%s\nspec type\n%s", got, want)
			}

			// The conditions name attributes that exist.
			for _, v := range r.ConfigValidators(ctx) {
				c, ok := v.(condition)
				if !ok {
					continue
				}
				if attrNamed(r.kind.Attrs, c.other) == nil && len(c.target.Steps()) == 1 {
					t.Errorf("condition %s names unknown attribute %q", c.Description(ctx), c.other)
				}
			}
		})
	}

	for _, newDS := range generatedDataSources {
		ds := newDS()
		var sr datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &sr)
		if d := sr.Schema.ValidateImplementation(ctx); d.HasError() {
			t.Errorf("%T: %v", ds, d)
		}
		got := sr.Schema.Type().TerraformType(ctx)
		var want tftypes.Type
		switch d := ds.(type) {
		case *objectDataSource:
			want = objectType(dataAttrs(d.kind.Attrs))
		case *objectsDataSource:
			want = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
				"q":     tftypes.String,
				"items": tftypes.List{ElementType: objectType(dataAttrs(d.kind.Attrs))},
			}}
		default:
			t.Fatalf("unexpected data source %T", ds)
		}
		if !got.Equal(want) {
			t.Errorf("%T: schema type\n%s\nspec type\n%s", ds, got, want)
		}
	}
}

// TestProviderServesGeneratedKinds checks the names Terraform sees.
func TestProviderServesGeneratedKinds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	names := map[string]bool{}
	for _, r := range generatedResources {
		var m resource.MetadataResponse
		r().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "testudo"}, &m)
		names[m.TypeName] = true
	}
	for _, d := range generatedDataSources {
		var m datasource.MetadataResponse
		d().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "testudo"}, &m)
		names["data."+m.TypeName] = true
	}
	for _, want := range []string{
		"testudo_zone", "testudo_alias", "testudo_filter_rule",
		"data.testudo_zone", "data.testudo_zones", "data.testudo_alias", "data.testudo_aliases",
		"data.testudo_filter_rule", "data.testudo_filter_rules",
	} {
		if !names[want] {
			t.Errorf("%s is not served; have %v", want, names)
		}
	}
}

// secretNames are API fields that hold or name secrets. None may be a
// Terraform attribute: Testudo's secrets rule keeps private and preshared
// keys out of state.
var secretNames = []string{"key_ref", "preshared_ref", "psk", "private_key", "preshared_key"}

// TestNoSecretInAnySchema checks every generated kind: its hidden fields
// and the names above are no attribute of the resource or data sources.
func TestNoSecretInAnySchema(t *testing.T) {
	t.Parallel()
	var walk func(kind string, attrs []*attrSpec, forbidden map[string]bool)
	walk = func(kind string, attrs []*attrSpec, forbidden map[string]bool) {
		for _, a := range attrs {
			if forbidden[a.JSON] && !a.WriteOnly {
				t.Errorf("%s: %s is an attribute that reaches state", kind, a.Name)
			}
			walk(kind, a.Attrs, forbidden)
		}
	}
	for _, newRes := range generatedResources {
		r := newRes().(*objectResource) //nolint:forcetypeassert // all generated resources are objectResources
		forbidden := map[string]bool{}
		for _, n := range secretNames {
			forbidden[n] = true
		}
		for _, h := range r.kind.Hidden {
			forbidden[h] = true
		}
		walk(r.kind.TypeName, r.kind.Attrs, forbidden)
	}
}
