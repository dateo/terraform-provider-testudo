// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testToken = "s3cret"

// newTestClient starts handler behind TLS and returns a client for it that
// does not sleep between retries.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(Config{
		Endpoint:   srv.URL + "/api/v1/",
		Token:      testToken,
		UserAgent:  "terraform-provider-testudo/test",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func writeProblem(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func TestNewValidatesConfig(t *testing.T) {
	t.Parallel()
	for name, cfg := range map[string]Config{
		"no endpoint": {Token: "x"},
		"bad scheme":  {Endpoint: "ftp://fw", Token: "x"},
		"no host":     {Endpoint: "https://", Token: "x"},
		"no token":    {Endpoint: "https://fw:8443"},
		"bad ca":      {Endpoint: "https://fw:8443", Token: "x", CACertPEM: "not a cert"},
		"unparseable": {Endpoint: "https://fw:8443/%zz", Token: "x"},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New succeeded, want an error", name)
		}
	}
}

func TestEndpointNormalised(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"https://fw:8443", "https://fw:8443/", "https://fw:8443/api/v1", "https://fw:8443/api/v1/"} {
		c, err := New(Config{Endpoint: in, Token: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Endpoint(); got != "https://fw:8443" {
			t.Errorf("%s: endpoint %q", in, got)
		}
	}
}

func TestRequestHeaders(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/whoami" {
			t.Errorf("path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "terraform-provider-testudo/test" {
			t.Errorf("User-Agent %q", got)
		}
		_, _ = io.WriteString(w, `{"name":"terraform","permissions":["*:*"],"token":true}`)
	})
	id, err := c.Whoami(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if id.Name != "terraform" || !id.Token || len(id.Permissions) != 1 {
		t.Errorf("identity %+v", id)
	}
}

func TestBadTokenIsUnauthorized(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeProblem(w, 401, `{"error":"unauthorized","message":"authentication required"}`)
	})
	_, err := c.Whoami(context.Background())
	if !IsUnauthorized(err) {
		t.Fatalf("err = %v, want 401", err)
	}
	if calls.Load() != 1 {
		t.Errorf("401 was retried: %d calls", calls.Load())
	}
	if !strings.Contains(err.Error(), "authentication required") {
		t.Errorf("message lost: %v", err)
	}
}

func TestTLSWithCACert(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"name":"x","permissions":[]}`)
	}))
	t.Cleanup(srv.Close)

	// Without the CA the handshake fails.
	c, err := New(Config{Endpoint: srv.URL, Token: "x", Retry: RetryPolicy{Attempts: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Whoami(context.Background()); err == nil {
		t.Fatal("untrusted certificate was accepted")
	}

	// insecure skips verification.
	c, _ = New(Config{Endpoint: srv.URL, Token: "x", Insecure: true})
	if _, err := c.Whoami(context.Background()); err != nil {
		t.Fatalf("insecure: %v", err)
	}

	// ca_cert_pem trusts the server's certificate.
	pem := certPEM(t, srv)
	c, _ = New(Config{Endpoint: srv.URL, Token: "x", CACertPEM: pem})
	if _, err := c.Whoami(context.Background()); err != nil {
		t.Fatalf("with CA: %v", err)
	}
}

func TestGetReturnsETagVersion(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/filter-rules/abc" {
			t.Errorf("path %q", r.URL.Path)
		}
		w.Header().Set("ETag", `"7"`)
		_, _ = io.WriteString(w, `{"id":"abc","name":"r1","version":7}`)
	})
	obj, v, err := c.Objects("filter-rules").Get(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if v != 7 || obj["name"] != "r1" {
		t.Errorf("got %v at %d", obj, v)
	}
}

func TestGetWithoutETagFails(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":"abc"}`)
	})
	if _, _, err := c.Objects("zones").Get(context.Background(), "abc"); err == nil {
		t.Fatal("missing ETag was accepted")
	}
}

func TestUpdateSendsIfMatchAndReadsPending(t *testing.T) {
	t.Parallel()
	deadline := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method %s", r.Method)
		}
		if got := r.Header.Get("If-Match"); got != `"3"` {
			t.Errorf("If-Match %q", got)
		}
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["name"] != "lan" {
			t.Errorf("body %v, %v", in, err)
		}
		w.Header().Set("ETag", `"4"`)
		w.Header().Set("Testudo-Pending", "42")
		w.Header().Set("Testudo-Confirm-By", deadline.Format(time.RFC3339))
		_, _ = io.WriteString(w, `{"id":"z1","name":"lan"}`)
	})
	_, v, wr, err := c.Objects("zones").Update(context.Background(), "z1", Object{"name": "lan"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v != 4 {
		t.Errorf("version %d", v)
	}
	want := WriteResult{Pending: 42, Index: 42, ConfirmBy: deadline}
	if wr != want {
		t.Errorf("write result %+v, want %+v", wr, want)
	}
}

func TestCreateAppliedDirectly(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/aliases" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("ETag", `"1"`)
		w.Header().Set("Testudo-Applied-Directly", "9")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"a1"}`)
	})
	_, v, wr, err := c.Objects("aliases").Create(context.Background(), Object{"id": "a1"})
	if err != nil {
		t.Fatal(err)
	}
	if v != 1 || !wr.AppliedDirectly || wr.Index != 9 || wr.Pending != 0 {
		t.Errorf("version %d, result %+v", v, wr)
	}
}

func TestDeleteSendsIfMatch(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.Header.Get("If-Match") != `"5"` {
			t.Errorf("%s If-Match %q", r.Method, r.Header.Get("If-Match"))
		}
		w.Header().Set("Testudo-Pending", "11")
		w.WriteHeader(http.StatusNoContent)
	})
	wr, err := c.Objects("zones").Delete(context.Background(), "z1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if wr.Pending != 11 {
		t.Errorf("result %+v", wr)
	}
}

func TestProblemDecoding(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		status int
		body   string
		check  func(*testing.T, error)
	}{
		{"not found", 404, `{"error":"not_found","message":"no such object"}`, func(t *testing.T, err error) {
			if !IsNotFound(err) {
				t.Error("not IsNotFound")
			}
		}},
		{"conflict", 409, `{"error":"conflict","message":"stale","current_version":8,"diff":[{"field":"name","yours":"a","current":"b"}]}`, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if !IsConflict(err) || IsInUse(err) || p.CurrentVersion != 8 || len(p.Diff) != 1 || p.Diff[0].Field != "name" {
				t.Errorf("problem %+v", p)
			}
		}},
		{"in use", 409, `{"error":"in_use","message":"referenced","used_by":[{"kind":"filter_rule","id":"r1","name":"allow","field":"from_zones"}]}`, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if !IsInUse(err) || IsConflict(err) || len(p.UsedBy) != 1 || p.UsedBy[0].Field != "from_zones" {
				t.Errorf("problem %+v", p)
			}
			if !strings.Contains(err.Error(), `used by filter_rule "allow"`) {
				t.Errorf("message %q", err)
			}
		}},
		{"invalid", 422, `{"error":"invalid","message":"invalid","fields":[{"field":"name","rule":"required","message":"is required"}]}`, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if len(p.Fields) != 1 || p.Fields[0].Rule != "required" {
				t.Errorf("problem %+v", p)
			}
			if !strings.Contains(err.Error(), "name: is required") {
				t.Errorf("message %q", err)
			}
		}},
		{"locked", 423, `{"error":"pending","message":"wait","pending":{"index":5,"actor":"alice","deadline":"2026-11-30T12:00:00Z"}}`, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if !IsLocked(err) || p.Pending == nil || p.Pending.Actor != "alice" || p.Pending.Index != 5 {
				t.Errorf("problem %+v", p)
			}
		}},
		{"stage failed", 502, `{"error":"stage_failed","message":"nft failed","stage":"nftables","phase":"apply","rolled_back":true}`, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if p.Stage != "nftables" || p.Phase != "apply" || !p.RolledBack {
				t.Errorf("problem %+v", p)
			}
		}},
		{"not json", 500, `<html>bad gateway</html>`, func(t *testing.T, err error) {
			p, ok := AsProblem(err)
			if !ok || p.Status != 500 || p.Code != "" || !strings.Contains(p.Message, "bad gateway") {
				t.Errorf("problem %+v", p)
			}
		}},
		{"empty body", 403, ``, func(t *testing.T, err error) {
			p, _ := AsProblem(err)
			if !IsForbidden(err) || p.Message != "Forbidden" {
				t.Errorf("problem %+v", p)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeProblem(w, tc.status, tc.body)
			})
			_, _, err := c.Objects("zones").Get(context.Background(), "x")
			if err == nil {
				t.Fatal("no error")
			}
			p, ok := AsProblem(err)
			if !ok || p.Status != tc.status {
				t.Fatalf("err %v", err)
			}
			tc.check(t, err)
		})
	}
}

func TestRetriesNotLeader(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			writeProblem(w, 503, `{"error":"not_leader","message":"x"}`)
		case 2:
			writeProblem(w, 503, `{"error":"no_quorum","message":"x"}`)
		default:
			w.Header().Set("ETag", `"1"`)
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"z"}`)
		}
	})
	if _, _, _, err := c.Objects("zones").Create(context.Background(), Object{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
}

func TestRetryGivesUp(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeProblem(w, 503, `{"error":"no_quorum","message":"x"}`)
	})
	_, err := c.Whoami(context.Background())
	if p, _ := AsProblem(err); p == nil || p.Code != "no_quorum" {
		t.Fatalf("err %v", err)
	}
	if int(calls.Load()) != DefaultRetry.Attempts {
		t.Errorf("calls = %d, want %d", calls.Load(), DefaultRetry.Attempts)
	}
}

func TestNoRetryOnHalted(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeProblem(w, 503, `{"error":"halted","message":"x"}`)
	})
	if _, err := c.Whoami(context.Background()); err == nil {
		t.Fatal("no error")
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}

func TestRetriesConnectionErrorOnRead(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			// Drop the connection without an answer.
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			_ = conn.Close()
			return
		}
		_, _ = io.WriteString(w, `{"index":3,"pending":null}`)
	})
	st, err := c.ApplyStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Index != 3 || st.Pending != nil || calls.Load() != 2 {
		t.Errorf("status %+v after %d calls", st, calls.Load())
	}
}

func TestNoRetryOfWriteAfterConnectionDrop(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	})
	_, _, _, err := c.Objects("zones").Create(context.Background(), Object{})
	var ce *ConnError
	if !errors.As(err, &ce) {
		t.Fatalf("err %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("a write that may have reached the server was retried: %d calls", calls.Load())
	}
}

func TestRetriesDialErrorOnWrite(t *testing.T) {
	t.Parallel()
	// A port nothing listens on: every dial is refused.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	c, err := New(Config{Endpoint: "http://" + addr, Token: "x", Retry: RetryPolicy{Attempts: 3, Initial: time.Millisecond, Max: time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	var sleeps int
	c.sleep = func(context.Context, time.Duration) error { sleeps++; return nil }
	_, _, _, err = c.Objects("zones").Create(context.Background(), Object{})
	var ce *ConnError
	if !errors.As(err, &ce) {
		t.Fatalf("err %v", err)
	}
	if sleeps != 2 {
		t.Errorf("sleeps = %d, want 2 (3 attempts)", sleeps)
	}
}

func TestRetryStopsAtContextDeadline(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, 503, `{"error":"not_leader","message":"x"}`)
	})
	c.retry = RetryPolicy{Attempts: 100, Initial: time.Hour, Max: time.Hour}
	c.sleep = sleepCtx
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.Whoami(ctx); err == nil {
		t.Fatal("no error")
	}
	if time.Since(start) > 5*time.Second {
		t.Error("retry ignored the context deadline")
	}
}

func TestConfirmAndRollback(t *testing.T) {
	t.Parallel()
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		if r.URL.Path == "/api/v1/apply/rollback" {
			writeProblem(w, 409, `{"error":"nothing_pending","message":"no change is waiting for confirmation"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := c.Rollback(context.Background(), "confirm failed")
	if p, _ := AsProblem(err); p == nil || p.Code != "nothing_pending" {
		t.Fatalf("rollback err %v", err)
	}
	want := []string{"POST /api/v1/apply/confirm ", `POST /api/v1/apply/rollback {"reason":"confirm failed"}`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("requests %q", got)
	}
}

func TestListAndPathEscaping(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/api/v1/zones":
			_, _ = io.WriteString(w, `[{"id":"a"},{"id":"b"}]`)
		case "/api/v1/zones/a%2Fb":
			w.Header().Set("ETag", `"2"`)
			_, _ = io.WriteString(w, `{"id":"a/b"}`)
		default:
			t.Errorf("path %q", r.URL.EscapedPath())
			writeProblem(w, 404, `{"error":"not_found","message":"x"}`)
		}
	})
	objs, err := c.Objects("/zones/").List(context.Background(), "")
	if err != nil || len(objs) != 2 {
		t.Fatalf("list %v, %v", objs, err)
	}
	if _, _, err := c.Objects("zones").Get(context.Background(), "a/b"); err != nil {
		t.Fatal(err)
	}
}

func TestParseETag(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Version{`"1"`: 1, `W/"12"`: 12, ` "3" `: 3} {
		if v, err := ParseETag(in); err != nil || v != want {
			t.Errorf("%s: %d, %v", in, v, err)
		}
	}
	for _, in := range []string{"", `"x"`, `"0"`, `"-1"`} {
		if _, err := ParseETag(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	if Version(7).ETag() != `"7"` {
		t.Error("ETag format")
	}
}
