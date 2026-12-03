// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"encoding/pem"
	"net/http/httptest"
	"testing"
)

// certPEM returns the test server's certificate as PEM.
func certPEM(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	cert := srv.Certificate()
	if cert == nil {
		t.Fatal("server has no certificate")
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
}
