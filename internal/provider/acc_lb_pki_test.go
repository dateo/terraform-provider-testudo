// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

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
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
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

// testLeafPEM makes a self-signed certificate for name and its private key
// (PKCS#8), both PEM, for an imported certificate.
func testLeafPEM(t *testing.T, name string) (chain, key string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: name},
		DNSNames:     []string{name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(90 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))
}

// TestAccCertificate: one certificate issued by Testudo's own authority
// (pki/issue) and one imported with its private key (pki/import, the key
// write-only). No private key and no key_ref reaches state; new names
// replace the issued certificate. ACME is left out: it would ask a real
// authority on the internet.
func TestAccCertificate(t *testing.T) {
	accNeeds(t, "certificate")
	issued, imported := accName("intra"), accName("shop")
	host := imported + ".example.org"
	chain, key := testLeafPEM(t, host)
	cfg := func(domain string) string {
		return accConfig(fmt.Sprintf(`
resource "testudo_certificate" "issued" {
  name    = %[1]q
  source  = "internal_ca"
  domains = [%[5]q]
}

resource "testudo_certificate" "imported" {
  name       = %[2]q
  source     = "import"
  domains    = [%[3]q]
  chain_pem  = %[4]q
  key_pem_wo = %[6]q
}
`, issued, imported, host, chain, domain, key))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: cfg(issued + ".example.org"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("testudo_certificate.issued", "chain_pem"),
					resource.TestCheckResourceAttrSet("testudo_certificate.issued", "not_after"),
					resource.TestCheckResourceAttr("testudo_certificate.imported", "domains.0", host),
					accCheckNoSecretsInState(key),
					accCheckSecretKept(t, "certificates", "testudo_certificate.issued", "key_ref"),
					accCheckSecretKept(t, "certificates", "testudo_certificate.imported", "key_ref"),
					accCheckNothingPending(t),
				),
			},
			{
				ResourceName:            "testudo_certificate.issued",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				Config: cfg(issued + "-2.example.org"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("testudo_certificate.issued", plancheck.ResourceActionReplace),
						plancheck.ExpectResourceAction("testudo_certificate.imported", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("testudo_certificate.issued", "domains.0", issued+"-2.example.org"),
					accCheckNoSecretsInState(key),
				),
			},
		},
	})
}
