// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Identity is the caller as /whoami reports it.
type Identity struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Token       bool     `json:"token,omitempty"`
	// May is, per kind, what the identity may do somewhere.
	May map[string]KindRights `json:"may,omitempty"`
}

// KindRights is what an identity may do with a kind's objects.
type KindRights struct {
	View   bool     `json:"view"`
	Create bool     `json:"create"`
	Delete bool     `json:"delete"`
	Update []string `json:"update,omitempty"`
}

// Pending is a change that is live but not yet confirmed.
type Pending struct {
	Index    int64     `json:"index"`
	Actor    string    `json:"actor"`
	Note     string    `json:"note,omitempty"`
	Deadline time.Time `json:"deadline"`
	Direct   bool      `json:"direct,omitempty"`
}

// ApplyStatus is the answer of GET /apply.
type ApplyStatus struct {
	// Index is the newest index in the configuration log.
	Index int64 `json:"index"`
	// Pending is the change waiting for confirmation, or nil.
	Pending *Pending `json:"pending"`
}

// Whoami returns the identity behind the token.
func (c *Client) Whoami(ctx context.Context) (*Identity, error) {
	resp, err := c.do(ctx, request{method: http.MethodGet, path: "/whoami"})
	if err != nil {
		return nil, err
	}
	var id Identity
	if err := json.Unmarshal(resp.body, &id); err != nil {
		return nil, fmt.Errorf("decoding /whoami: %w", err)
	}
	return &id, nil
}

// ApplyStatus returns the change waiting for confirmation, if any.
func (c *Client) ApplyStatus(ctx context.Context) (*ApplyStatus, error) {
	resp, err := c.do(ctx, request{method: http.MethodGet, path: "/apply"})
	if err != nil {
		return nil, err
	}
	var st ApplyStatus
	if err := json.Unmarshal(resp.body, &st); err != nil {
		return nil, fmt.Errorf("decoding /apply: %w", err)
	}
	return &st, nil
}

// Confirm keeps the pending change. It answers 409 nothing_pending when no
// change waits.
func (c *Client) Confirm(ctx context.Context) error {
	_, err := c.do(ctx, request{method: http.MethodPost, path: "/apply/confirm"})
	return err
}

// Rollback takes the pending change back now.
func (c *Client) Rollback(ctx context.Context, reason string) error {
	var body any
	if reason != "" {
		body = map[string]string{"reason": reason}
	}
	_, err := c.do(ctx, request{method: http.MethodPost, path: "/apply/rollback", body: body})
	return err
}

// CreateKeys POSTs to path (below /api/v1, such as wg/tunnel-key) and
// returns the answer's fields. Testudo makes key material there, keeps the
// secret part in the node's secret store, and answers with what may leave
// the node.
func (c *Client) CreateKeys(ctx context.Context, path string) (map[string]any, error) {
	return c.CreateKeysWith(ctx, path, nil)
}

// CreateKeysWith is CreateKeys with a request body (pki/issue takes the
// domains, pki/import the chain and the private key).
func (c *Client) CreateKeysWith(ctx context.Context, path string, body map[string]any) (map[string]any, error) {
	req := request{method: http.MethodPost, path: "/" + strings.Trim(path, "/")}
	if body != nil {
		req.body = body
	}
	resp, err := c.do(ctx, req)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := decodeJSON(resp.body, &out); err != nil {
		return nil, fmt.Errorf("decoding /%s: %w", path, err)
	}
	return out, nil
}
