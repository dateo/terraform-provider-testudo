// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

// Package provider implements the testudo Terraform provider.
package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var _ provider.Provider = (*testudoProvider)(nil)

// testudoProvider is the provider implementation. It has no configuration
// and no resources yet; those follow in later changes.
type testudoProvider struct {
	version string
}

// New returns a constructor for the provider, as providerserver expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &testudoProvider{version: version}
	}
}

func (p *testudoProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "testudo"
	resp.Version = p.version
}

func (p *testudoProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The testudo provider manages the configuration model of a [Testudo](https://github.com/noahzmr/testudo) firewall through its REST API.",
	}
}

func (p *testudoProvider) Configure(_ context.Context, _ provider.ConfigureRequest, _ *provider.ConfigureResponse) {
}

func (p *testudoProvider) Resources(_ context.Context) []func() resource.Resource {
	return nil
}

func (p *testudoProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
