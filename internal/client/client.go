// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

// Package client is a small client for Testudo's configuration API
// (https://<host>:8443/api/v1). Objects travel as untyped maps: their typed
// shape lives in the generated resource code, not here.
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// apiPrefix is the path every API route starts with.
const apiPrefix = "/api/v1"

// Config holds what New needs to build a Client.
type Config struct {
	// Endpoint is the base URL of Testudo, such as https://fw.example:8443.
	// A trailing /api/v1 is accepted and ignored.
	Endpoint string
	// Token is sent as "Authorization: Bearer <token>".
	Token string
	// CACertPEM, when set, is the only CA trusted for the server certificate.
	CACertPEM string
	// Insecure skips verification of the server certificate.
	Insecure bool
	// Timeout bounds one HTTP request. Zero means 60 seconds.
	Timeout time.Duration
	// UserAgent is sent with every request.
	UserAgent string

	// Retry controls retries of transient failures. The zero value uses
	// DefaultRetry.
	Retry RetryPolicy

	// HTTPClient replaces the client built from the TLS settings above;
	// tests use it.
	HTTPClient *http.Client
}

// RetryPolicy says how often and how long to retry a request that failed
// with 503 not_leader/no_quorum or a connection error.
type RetryPolicy struct {
	// Attempts is the total number of tries, including the first.
	Attempts int
	// Initial is the first backoff; it doubles up to Max.
	Initial time.Duration
	Max     time.Duration
}

// DefaultRetry is used when Config.Retry is the zero value.
var DefaultRetry = RetryPolicy{Attempts: 5, Initial: 500 * time.Millisecond, Max: 8 * time.Second}

// Client talks to one Testudo instance. It is safe for concurrent use.
type Client struct {
	base      *url.URL
	token     string
	userAgent string
	http      *http.Client
	retry     RetryPolicy
	// sleep waits between retries; tests replace it.
	sleep func(context.Context, time.Duration) error

	// writeSem serializes Write: one change at a time per provider.
	writeSem    chan struct{}
	lockBackoff LockBackoff
}

// New checks cfg and returns a Client.
func New(cfg Config) (*Client, error) {
	base, err := parseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		return nil, errors.New("no API token: set token in the provider block or TESTUDO_TOKEN")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.Retry.Attempts <= 0 {
		cfg.Retry = DefaultRetry
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "terraform-provider-testudo"
	}

	hc := cfg.HTTPClient
	if hc == nil {
		tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
		if cfg.CACertPEM != "" {
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM([]byte(cfg.CACertPEM)) {
				return nil, errors.New("ca_cert_pem holds no PEM certificate")
			}
			tlsConf.RootCAs = pool
		}
		if cfg.Insecure {
			tlsConf.InsecureSkipVerify = true //nolint:gosec // explicitly requested by the user
		}
		tr := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the default transport is always *http.Transport
		tr.TLSClientConfig = tlsConf
		hc = &http.Client{Transport: tr, Timeout: cfg.Timeout}
	}

	return &Client{
		base:        base,
		token:       cfg.Token,
		userAgent:   cfg.UserAgent,
		http:        hc,
		retry:       cfg.Retry,
		sleep:       sleepCtx,
		writeSem:    make(chan struct{}, 1),
		lockBackoff: DefaultLockBackoff,
	}, nil
}

func parseEndpoint(s string) (*url.URL, error) {
	if s == "" {
		return nil, errors.New("no endpoint: set endpoint in the provider block or TESTUDO_ENDPOINT")
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("endpoint %q: %w", s, err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("endpoint %q: the scheme must be https (or http)", s)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("endpoint %q has no host", s)
	}
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), apiPrefix)
	u.RawQuery, u.Fragment = "", ""
	return u, nil
}

// Endpoint returns the base URL the client talks to.
func (c *Client) Endpoint() string { return c.base.String() }

// request is one API call.
type request struct {
	method string
	// path is relative to /api/v1, starting with a slash.
	path   string
	query  url.Values
	body   any
	header http.Header
}

// response is a successful (2xx) answer.
type response struct {
	status int
	header http.Header
	body   []byte
}

// do sends req, retrying transient failures, and turns non-2xx answers into
// a *Problem.
func (c *Client) do(ctx context.Context, req request) (*response, error) {
	var body []byte
	if req.body != nil {
		var err error
		if body, err = json.Marshal(req.body); err != nil {
			return nil, fmt.Errorf("encoding request body: %w", err)
		}
	}

	wait := c.retry.Initial
	for attempt := 1; ; attempt++ {
		resp, err := c.once(ctx, req, body)
		if err == nil {
			return resp, nil
		}
		if attempt >= c.retry.Attempts || !retryable(req.method, err) || ctx.Err() != nil {
			return nil, err
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			return nil, err
		}
		wait = min(wait*2, c.retry.Max)
	}
}

func (c *Client) once(ctx context.Context, req request, body []byte) (*response, error) {
	// req.path is already escaped (ids go through url.PathEscape).
	target := c.base.String() + apiPrefix + req.path
	if len(req.query) > 0 {
		target += "?" + req.query.Encode()
	}

	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	hr, err := http.NewRequestWithContext(ctx, req.method, target, rd)
	if err != nil {
		return nil, err
	}
	for k, vs := range req.header {
		for _, v := range vs {
			hr.Header.Add(k, v)
		}
	}
	hr.Header.Set("Authorization", "Bearer "+c.token)
	hr.Header.Set("User-Agent", c.userAgent)
	hr.Header.Set("Accept", "application/json")
	if body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}

	hresp, err := c.http.Do(hr)
	if err != nil {
		return nil, &ConnError{Method: req.method, Path: req.path, Err: err}
	}
	defer func() { _ = hresp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(hresp.Body, 64<<20))
	if err != nil {
		return nil, &ConnError{Method: req.method, Path: req.path, Err: err}
	}
	if hresp.StatusCode >= 200 && hresp.StatusCode < 300 {
		return &response{status: hresp.StatusCode, header: hresp.Header, body: data}, nil
	}
	return nil, decodeProblem(req.method, req.path, hresp.StatusCode, hresp.Header, data)
}

// ConnError is a request that got no HTTP answer.
type ConnError struct {
	Method, Path string
	Err          error
}

func (e *ConnError) Error() string {
	return fmt.Sprintf("%s %s%s: %v", e.Method, apiPrefix, e.Path, e.Err)
}

func (e *ConnError) Unwrap() error { return e.Err }

// retryable reports whether a failed request may be sent again.
//
// A 503 not_leader or no_quorum means the server refused the request before
// doing anything, so every method may be retried. A connection error is
// retried for reads; for writes only when the connection was never made,
// because a write that reached the server may already have been applied.
func retryable(method string, err error) bool {
	var p *Problem
	if errors.As(err, &p) {
		return p.Status == http.StatusServiceUnavailable && (p.Code == "not_leader" || p.Code == "no_quorum")
	}
	var ce *ConnError
	if !errors.As(err, &ce) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if method == http.MethodGet || method == http.MethodHead {
		return true
	}
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
