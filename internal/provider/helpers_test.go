// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"encoding/pem"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// testCertPEM returns a TLS test server's certificate as PEM.
func testCertPEM(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
}

// testAccPreCheck skips an acceptance test when no Testudo is configured.
// scripts/testenv.sh prints the variables it needs.
func testAccPreCheck(t *testing.T) {
	t.Helper()
	for _, k := range []string{envEndpoint, envToken} {
		if os.Getenv(k) == "" {
			t.Fatalf("%s must be set for acceptance tests (see scripts/testenv.sh)", k)
		}
	}
}

func stringsReader(s string) *strings.Reader { return strings.NewReader(s) }
