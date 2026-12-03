// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Object is one model object as the API sends and takes it.
type Object = map[string]any

// Version is an object's version, from its ETag. It goes back in If-Match.
type Version int64

// ETag formats v as the API's ETag and If-Match value.
func (v Version) ETag() string { return `"` + strconv.FormatInt(int64(v), 10) + `"` }

// ParseETag reads a version from an ETag header value. Weak tags are
// accepted; the server sends strong ones.
func ParseETag(s string) (Version, error) {
	s = strings.Trim(strings.TrimPrefix(strings.TrimSpace(s), "W/"), `"`)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("unexpected ETag %q", s)
	}
	return Version(n), nil
}

// WriteResult is what a write left behind for commit-confirm.
type WriteResult struct {
	// Pending is the index of the change that now waits for confirmation,
	// from Testudo-Pending; zero when nothing waits.
	Pending int64
	// ConfirmBy is when Testudo rolls the pending change back by itself.
	ConfirmBy time.Time
	// AppliedDirectly is set when the change altered nothing running and
	// needs no confirm (Testudo-Applied-Directly).
	AppliedDirectly bool
	// Index is the change's index in the configuration log, from either
	// header.
	Index int64
}

// Objects is the client for one kind, keyed by its URL path segment
// (zones, aliases, filter-rules, ...).
type Objects struct {
	c    *Client
	path string
}

// Objects returns the client for the kind at /api/v1/<segment>.
func (c *Client) Objects(segment string) *Objects {
	return &Objects{c: c, path: "/" + strings.Trim(segment, "/")}
}

func (o *Objects) item(id string) string { return o.path + "/" + url.PathEscape(id) }

// List returns every object of the kind the token may see. A non-empty q
// filters with the console's query terms (?q=).
func (o *Objects) List(ctx context.Context, q string) ([]Object, error) {
	req := request{method: http.MethodGet, path: o.path}
	if q != "" {
		req.query = url.Values{"q": {q}}
	}
	resp, err := o.c.do(ctx, req)
	if err != nil {
		return nil, err
	}
	var out []Object
	if err := decodeJSON(resp.body, &out); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", o.path, err)
	}
	return out, nil
}

// decodeJSON decodes numbers as json.Number, so that integers keep every
// digit.
func decodeJSON(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(v)
}

// Get returns one object and its version.
func (o *Objects) Get(ctx context.Context, id string) (Object, Version, error) {
	resp, err := o.c.do(ctx, request{method: http.MethodGet, path: o.item(id)})
	if err != nil {
		return nil, 0, err
	}
	return decodeObject(o.item(id), resp)
}

// Create sends a new object. The caller may set its id; the server makes
// one up when it is empty.
func (o *Objects) Create(ctx context.Context, obj Object) (Object, Version, WriteResult, error) {
	resp, err := o.c.do(ctx, request{method: http.MethodPost, path: o.path, body: obj})
	if err != nil {
		return nil, 0, WriteResult{}, err
	}
	out, v, err := decodeObject(o.path, resp)
	return out, v, writeResult(resp.header), err
}

// Update replaces an object. ifMatch is the version the change is based
// on; a different current version answers 409 conflict.
func (o *Objects) Update(ctx context.Context, id string, obj Object, ifMatch Version) (Object, Version, WriteResult, error) {
	resp, err := o.c.do(ctx, request{
		method: http.MethodPut, path: o.item(id), body: obj,
		header: http.Header{"If-Match": {ifMatch.ETag()}},
	})
	if err != nil {
		return nil, 0, WriteResult{}, err
	}
	out, v, err := decodeObject(o.item(id), resp)
	return out, v, writeResult(resp.header), err
}

// Delete removes an object at version ifMatch.
func (o *Objects) Delete(ctx context.Context, id string, ifMatch Version) (WriteResult, error) {
	resp, err := o.c.do(ctx, request{
		method: http.MethodDelete, path: o.item(id),
		header: http.Header{"If-Match": {ifMatch.ETag()}},
	})
	if err != nil {
		return WriteResult{}, err
	}
	return writeResult(resp.header), nil
}

// put sends obj to a sub-resource (path below /api/v1) with method (PUT
// when empty), such as credentials/<id>/value. An answer with an object
// returns it with its version; one without (204) returns nil.
func (c *Client) put(ctx context.Context, method, path string, obj Object) (Object, Version, WriteResult, error) {
	if method == "" {
		method = http.MethodPut
	}
	p := "/" + strings.Trim(path, "/")
	resp, err := c.do(ctx, request{method: method, path: p, body: obj})
	if err != nil {
		return nil, 0, WriteResult{}, err
	}
	if len(bytes.TrimSpace(resp.body)) == 0 {
		return nil, 0, writeResult(resp.header), nil
	}
	out, v, err := decodeObject(p, resp)
	return out, v, writeResult(resp.header), err
}

func decodeObject(path string, resp *response) (Object, Version, error) {
	var out Object
	if err := decodeJSON(resp.body, &out); err != nil {
		return nil, 0, fmt.Errorf("decoding %s: %w", path, err)
	}
	v, err := ParseETag(resp.header.Get("ETag"))
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", path, err)
	}
	return out, v, nil
}

func writeResult(h http.Header) WriteResult {
	var r WriteResult
	if s := h.Get("Testudo-Applied-Directly"); s != "" {
		r.AppliedDirectly = true
		r.Index, _ = strconv.ParseInt(s, 10, 64)
	}
	if s := h.Get("Testudo-Pending"); s != "" {
		r.Pending, _ = strconv.ParseInt(s, 10, 64)
		r.Index = r.Pending
		r.ConfirmBy, _ = time.Parse(time.RFC3339, h.Get("Testudo-Confirm-By"))
	}
	return r
}
