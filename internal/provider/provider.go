// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

// Package provider implements the testudo Terraform provider.
package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/dateo/terraform-provider-testudo/internal/client"
)

// Environment variables read when the provider block leaves a setting out.
const (
	envEndpoint = "TESTUDO_ENDPOINT"
	envToken    = "TESTUDO_TOKEN"
	envInsecure = "TESTUDO_INSECURE"
)

const defaultTimeout = 60 * time.Second

var _ provider.Provider = (*testudoProvider)(nil)

// testudoProvider is the provider implementation.
type testudoProvider struct {
	version string
	// newClient builds the API client; tests replace it.
	newClient func(client.Config) (*client.Client, error)
}

// providerModel is the provider block.
type providerModel struct {
	Endpoint  types.String `tfsdk:"endpoint"`
	Token     types.String `tfsdk:"token"`
	CACertPEM types.String `tfsdk:"ca_cert_pem"`
	Insecure  types.Bool   `tfsdk:"insecure"`
	Timeout   types.String `tfsdk:"timeout"`
}

// providerData is handed to every resource and data source in Configure.
type providerData struct {
	Client *client.Client
}

// New returns a constructor for the provider, as providerserver expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &testudoProvider{version: version, newClient: client.New}
	}
}

func (p *testudoProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "testudo"
	resp.Version = p.version
}

func (p *testudoProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The testudo provider manages the configuration model of a [Testudo](https://github.com/dateo/testudo) firewall through its REST API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Base URL of the Testudo API, such as `https://fw.example.net:8443`. A trailing `/api/v1` is accepted. Falls back to `" + envEndpoint + "`.",
				Optional:            true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "API token, sent as `Authorization: Bearer`. Create one with `POST /api/v1/tokens` or in the console. Falls back to `" + envToken + "`.",
				Optional:            true,
				Sensitive:           true,
			},
			"ca_cert_pem": schema.StringAttribute{
				MarkdownDescription: "PEM-encoded CA certificate that signed the server certificate. When set, it is the only CA trusted.",
				Optional:            true,
			},
			"insecure": schema.BoolAttribute{
				MarkdownDescription: "Skip verification of the server certificate. Only for tests. Falls back to `" + envInsecure + "` (`1` or `true`).",
				Optional:            true,
			},
			"timeout": schema.StringAttribute{
				MarkdownDescription: "Timeout of one HTTP request, as a Go duration such as `30s` or `2m`. Defaults to `60s`.",
				Optional:            true,
			},
		},
	}
}

func (p *testudoProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A value only known after apply (another resource's output) cannot be
	// used to configure the client.
	for name, v := range map[string]interface{ IsUnknown() bool }{
		"endpoint": cfg.Endpoint, "token": cfg.Token, "ca_cert_pem": cfg.CACertPEM,
		"insecure": cfg.Insecure, "timeout": cfg.Timeout,
	} {
		if v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unknown provider setting",
				"The provider cannot be configured with "+name+" while its value is only known after apply. Set it to a static value or use the environment variable.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := stringOr(cfg.Endpoint, os.Getenv(envEndpoint))
	token := stringOr(cfg.Token, os.Getenv(envToken))
	if endpoint == "" {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "Missing Testudo endpoint",
			"Set endpoint in the provider block or the "+envEndpoint+" environment variable, such as https://fw.example.net:8443.")
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"), "Missing Testudo API token",
			"Set token in the provider block or the "+envToken+" environment variable.")
	}

	insecure := cfg.Insecure.ValueBool()
	if cfg.Insecure.IsNull() {
		if s := os.Getenv(envInsecure); s != "" {
			b, err := strconv.ParseBool(s)
			if err != nil {
				resp.Diagnostics.AddError("Invalid "+envInsecure, fmt.Sprintf("%q is not a boolean: use 1, 0, true or false.", s))
			}
			insecure = b
		}
	}

	timeout := defaultTimeout
	if s := cfg.Timeout.ValueString(); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			resp.Diagnostics.AddAttributeError(path.Root("timeout"), "Invalid timeout",
				fmt.Sprintf("%q is not a positive duration such as 30s or 2m.", s))
		}
		timeout = d
	}
	if resp.Diagnostics.HasError() {
		return
	}

	c, err := p.newClient(client.Config{
		Endpoint:  endpoint,
		Token:     token,
		CACertPEM: cfg.CACertPEM.ValueString(),
		Insecure:  insecure,
		Timeout:   timeout,
		UserAgent: "terraform-provider-testudo/" + p.version,
	})
	if err != nil {
		resp.Diagnostics.AddError("Invalid provider configuration", err.Error())
		return
	}

	// Check the token now so that a wrong one fails before any plan.
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if _, err := c.Whoami(wctx); err != nil {
		summary, detail := whoamiError(c.Endpoint(), err)
		resp.Diagnostics.AddError(summary, detail)
		return
	}

	data := &providerData{Client: c}
	resp.ResourceData = data
	resp.DataSourceData = data
}

// whoamiError explains why the /whoami check failed.
func whoamiError(endpoint string, err error) (string, string) {
	switch {
	case client.IsUnauthorized(err):
		return "Testudo refused the API token",
			fmt.Sprintf("%s answered 401 to /api/v1/whoami: the token is wrong, expired or revoked. Check token or %s.\n\n%v", endpoint, envToken, err)
	case client.IsForbidden(err):
		return "The API token may not read its identity",
			fmt.Sprintf("%s answered 403 to /api/v1/whoami.\n\n%v", endpoint, err)
	}
	var ce *client.ConnError
	if errors.As(err, &ce) {
		return "Cannot reach Testudo",
			fmt.Sprintf("Connecting to %s failed. Check endpoint, the network, and the server certificate (ca_cert_pem, insecure).\n\n%v", endpoint, err)
	}
	return "Checking the Testudo connection failed", err.Error()
}

func stringOr(v types.String, fallback string) string {
	if s := v.ValueString(); s != "" {
		return s
	}
	return fallback
}

func (p *testudoProvider) Resources(_ context.Context) []func() resource.Resource {
	return generatedResources
}

func (p *testudoProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return generatedDataSources
}
