// Copyright (c) dateo
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests for group 6b of #9: the load balancer (lb_backend_pool,
// lb_service, lb_router, middleware) and certificate_authority. The load
// balancer runs in Traefik, which the test image does not have, so its
// objects are scoped to a node made for the test (accForeignNode).

// TestAccLoadBalancer: a pool with two backends and an HTTP health check,
// a middleware, a service in a zone, and a router that ties them together.
func TestAccLoadBalancer(t *testing.T) {
	node := accForeignNode(t)
	zone, pool, mw, svc, rt := accName("dmz"), accName("pool"), accName("mw"), accName("svc"), accName("rt")
	cfg := func(weight int, priority int) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_zone" "dmz" {
  name           = %[1]q
  default_action = "drop"
}

resource "testudo_lb_backend_pool" "app" {
  name      = %[2]q
  scope     = %[6]q
  algorithm = "weighted_round_robin"
  backends = [
    { address = "198.51.100.21:8080", weight = %[7]d },
    { address = "198.51.100.22:8080", weight = 1 },
  ]
  health_check = {
    type     = "http"
    path     = "/healthz"
    interval = "10s"
  }
}

resource "testudo_middleware" "compress" {
  name  = %[3]q
  scope = %[6]q
  type  = "compress"
}

resource "testudo_lb_service" "web" {
  name         = %[4]q
  scope        = %[6]q
  mode         = "proxy"
  protocol     = "http"
  port         = 8080
  zone         = testudo_zone.dmz.id
  default_pool = testudo_lb_backend_pool.app.id
  enabled      = true
}

resource "testudo_lb_router" "app" {
  name        = %[5]q
  scope       = %[6]q
  service     = testudo_lb_service.web.id
  pool        = testudo_lb_backend_pool.app.id
  tls         = "none"
  hosts       = ["app.example.org"]
  path_prefix = "/"
  middlewares = [testudo_middleware.compress.id]
  priority    = %[8]d
  enabled     = true
}
`, zone, pool, mw, svc, rt, node, weight, priority))
	}
	resource.Test(t, accLifecycle(t,
		cfg(2, 10),
		cfg(3, 20),
		[]string{"testudo_lb_backend_pool.app", "testudo_lb_router.app"},
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_lb_backend_pool.app", "backends.#", "2"),
			resource.TestCheckResourceAttr("testudo_lb_backend_pool.app", "health_check.path", "/healthz"),
			resource.TestCheckResourceAttrPair("testudo_lb_router.app", "service", "testudo_lb_service.web", "id"),
			resource.TestCheckTypeSetElemAttrPair("testudo_lb_router.app", "middlewares.*", "testudo_middleware.compress", "id"),
		),
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("testudo_lb_backend_pool.app", "backends.0.weight", "3"),
			resource.TestCheckResourceAttr("testudo_lb_router.app", "priority", "20"),
		),
	))
}

// testCAPEM makes a self-signed CA certificate for an external authority.
func testCAPEM(t *testing.T, cn string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// TestAccCertificateAuthority: an external authority (an existing PKI) by
// its CA certificate, with OCSP and CRLs.
func TestAccCertificateAuthority(t *testing.T) {
	accNeeds(t, "certificate_authority")
	name := accName("ca")
	ca := testCAPEM(t, name)
	cfg := func(ocsp bool, crl string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_certificate_authority" "corp" {
  name      = %q
  source    = "external"
  chain_pem = %q
  ocsp      = %t
  ocsp_url  = "http://pki.example.org/ocsp"
  crl_urls  = [%q]
}
`, name, ca, ocsp, crl))
	}
	resource.Test(t, accLifecycle(t,
		cfg(true, "http://pki.example.org/root.crl"),
		cfg(false, "http://pki.example.org/root-2.crl"),
		[]string{"testudo_certificate_authority.corp"},
		resource.TestCheckResourceAttr("testudo_certificate_authority.corp", "source", "external"),
		resource.TestCheckResourceAttr("testudo_certificate_authority.corp", "crl_urls.0", "http://pki.example.org/root-2.crl"),
	))
}
