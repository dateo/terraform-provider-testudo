// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// configure runs the provider's Configure with the given provider block.
// Attributes left out are null.
func configure(t *testing.T, attrs map[string]tftypes.Value) provider.ConfigureResponse {
	t.Helper()
	ctx := context.Background()
	p := New("test")()

	var sr provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &sr)
	typ := sr.Schema.Type().TerraformType(ctx).(tftypes.Object) //nolint:forcetypeassert // a schema is always an object

	vals := map[string]tftypes.Value{}
	for name, at := range typ.AttributeTypes {
		vals[name] = tftypes.NewValue(at, nil)
	}
	for name, v := range attrs {
		vals[name] = v
	}

	var resp provider.ConfigureResponse
	p.Configure(ctx, provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: sr.Schema, Raw: tftypes.NewValue(typ, vals)},
	}, &resp)
	return resp
}

func str(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

// clearEnv unsets the provider's environment variables for one test.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{envEndpoint, envToken, envInsecure} {
		t.Setenv(k, "")
	}
}

func whoamiServer(t *testing.T, wantToken string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/whoami" {
			http.NotFound(w, r)
			return
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "terraform-provider-testudo/") {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"unauthorized","message":"authentication required"}`)
			return
		}
		_, _ = io.WriteString(w, `{"name":"terraform","permissions":["*"]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func diagText(resp provider.ConfigureResponse) string {
	var b strings.Builder
	for _, d := range resp.Diagnostics {
		b.WriteString(d.Summary() + ": " + d.Detail() + "\n")
	}
	return b.String()
}

func TestConfigureFromBlock(t *testing.T) {
	clearEnv(t)
	srv := whoamiServer(t, "good")
	resp := configure(t, map[string]tftypes.Value{
		"endpoint": str(srv.URL),
		"token":    str("good"),
		"insecure": tftypes.NewValue(tftypes.Bool, true),
		"timeout":  str("5s"),
	})
	if resp.Diagnostics.HasError() {
		t.Fatal(diagText(resp))
	}
	data, ok := resp.ResourceData.(*providerData)
	if !ok || data.Client == nil || resp.DataSourceData != resp.ResourceData {
		t.Fatalf("provider data %#v", resp.ResourceData)
	}
}

func TestConfigureFromEnvironment(t *testing.T) {
	srv := whoamiServer(t, "envtoken")
	t.Setenv(envEndpoint, srv.URL+"/api/v1")
	t.Setenv(envToken, "envtoken")
	t.Setenv(envInsecure, "1")
	if resp := configure(t, nil); resp.Diagnostics.HasError() {
		t.Fatal(diagText(resp))
	}
}

func TestConfigureBlockOverridesEnvironment(t *testing.T) {
	srv := whoamiServer(t, "block")
	t.Setenv(envEndpoint, "https://wrong.invalid:8443")
	t.Setenv(envToken, "env")
	t.Setenv(envInsecure, "1")
	resp := configure(t, map[string]tftypes.Value{"endpoint": str(srv.URL), "token": str("block")})
	if resp.Diagnostics.HasError() {
		t.Fatal(diagText(resp))
	}
}

func TestConfigureWithCACert(t *testing.T) {
	clearEnv(t)
	srv := whoamiServer(t, "good")
	pem := testCertPEM(t, srv)
	resp := configure(t, map[string]tftypes.Value{"endpoint": str(srv.URL), "token": str("good"), "ca_cert_pem": str(pem)})
	if resp.Diagnostics.HasError() {
		t.Fatal(diagText(resp))
	}
}

func TestConfigureBadToken(t *testing.T) {
	clearEnv(t)
	srv := whoamiServer(t, "good")
	resp := configure(t, map[string]tftypes.Value{
		"endpoint": str(srv.URL), "token": str("wrong"), "insecure": tftypes.NewValue(tftypes.Bool, true),
	})
	if got := diagText(resp); !strings.Contains(got, "Testudo refused the API token") {
		t.Fatalf("diagnostics: %s", got)
	}
	if resp.ResourceData != nil {
		t.Error("provider data set after a failed check")
	}
}

func TestConfigureUnreachable(t *testing.T) {
	clearEnv(t)
	srv := whoamiServer(t, "good")
	url := srv.URL
	srv.Close()
	resp := configure(t, map[string]tftypes.Value{
		"endpoint": str(url), "token": str("good"), "insecure": tftypes.NewValue(tftypes.Bool, true), "timeout": str("2s"),
	})
	if got := diagText(resp); !strings.Contains(got, "Cannot reach Testudo") {
		t.Fatalf("diagnostics: %s", got)
	}
}

func TestConfigureUntrustedCertificate(t *testing.T) {
	clearEnv(t)
	srv := whoamiServer(t, "good")
	resp := configure(t, map[string]tftypes.Value{"endpoint": str(srv.URL), "token": str("good")})
	if got := diagText(resp); !strings.Contains(got, "Cannot reach Testudo") || !strings.Contains(got, "certificate") {
		t.Fatalf("diagnostics: %s", got)
	}
}

func TestConfigureValidation(t *testing.T) {
	cases := map[string]struct {
		attrs map[string]tftypes.Value
		env   map[string]string
		want  string
	}{
		"missing endpoint": {attrs: map[string]tftypes.Value{"token": str("x")}, want: "Missing Testudo endpoint"},
		"missing token":    {attrs: map[string]tftypes.Value{"endpoint": str("https://fw:8443")}, want: "Missing Testudo API token"},
		"bad timeout": {attrs: map[string]tftypes.Value{"endpoint": str("https://fw:8443"), "token": str("x"), "timeout": str("soon")},
			want: "Invalid timeout"},
		"bad insecure env": {attrs: map[string]tftypes.Value{"endpoint": str("https://fw:8443"), "token": str("x")},
			env: map[string]string{envInsecure: "maybe"}, want: "Invalid " + envInsecure},
		"bad scheme": {attrs: map[string]tftypes.Value{"endpoint": str("fw:8443"), "token": str("x")}, want: "Invalid provider configuration"},
		"bad ca":     {attrs: map[string]tftypes.Value{"endpoint": str("https://fw:8443"), "token": str("x"), "ca_cert_pem": str("nope")}, want: "no PEM certificate"},
		"unknown endpoint": {attrs: map[string]tftypes.Value{"endpoint": tftypes.NewValue(tftypes.String, tftypes.UnknownValue), "token": str("x")},
			want: "Unknown provider setting"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			resp := configure(t, tc.attrs)
			if got := diagText(resp); !resp.Diagnostics.HasError() || !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics %q, want %q", got, tc.want)
			}
		})
	}
}
