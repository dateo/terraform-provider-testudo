// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Problem is an error answer of the API (Problem JSON). Which of the detail
// fields are set depends on Code.
type Problem struct {
	// Status is the HTTP status code.
	Status int `json:"-"`
	// Method and Path name the request that failed.
	Method string `json:"-"`
	Path   string `json:"-"`

	// Code is the machine-readable error, such as not_found, conflict,
	// in_use, invalid, inconsistent, stage_failed, pending or not_leader.
	Code    string `json:"error"`
	Message string `json:"message"`

	// conflict
	CurrentVersion int64       `json:"current_version,omitempty"`
	Diff           []FieldDiff `json:"diff,omitempty"`
	// invalid
	Fields []FieldError `json:"fields,omitempty"`
	// inconsistent
	Problems []IntegrityProblem `json:"problems,omitempty"`
	// in_use
	UsedBy []Use `json:"used_by,omitempty"`
	// pending (423)
	Pending *Pending `json:"pending,omitempty"`
	// stage_failed
	Stage      string `json:"stage,omitempty"`
	Phase      string `json:"phase,omitempty"`
	RolledBack bool   `json:"rolled_back,omitempty"`
}

// FieldError is one refused field of an invalid object.
type FieldError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
	Value   string `json:"value,omitempty"`
}

// FieldDiff is one field that differs between the caller's version and the
// current one.
type FieldDiff struct {
	Field   string `json:"field"`
	Yours   any    `json:"yours"`
	Current any    `json:"current"`
}

// IntegrityProblem is one broken reference or rule across objects.
type IntegrityProblem struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Use is an object that references the one that was to be deleted.
type Use struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Field string `json:"field"`
	Role  string `json:"role,omitempty"`
}

func (p *Problem) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s%s: %d", p.Method, apiPrefix, p.Path, p.Status)
	if p.Code != "" {
		fmt.Fprintf(&b, " %s", p.Code)
	}
	if p.Message != "" {
		fmt.Fprintf(&b, ": %s", p.Message)
	}
	for _, f := range p.Fields {
		fmt.Fprintf(&b, "; %s: %s", f.Field, f.Message)
	}
	for _, x := range p.Problems {
		fmt.Fprintf(&b, "; %s %q: %s", x.Kind, x.Name, x.Message)
	}
	for _, u := range p.UsedBy {
		fmt.Fprintf(&b, "; used by %s %q (%s)", u.Kind, u.Name, u.Field)
	}
	if p.Stage != "" {
		fmt.Fprintf(&b, " (stage %s, phase %s, rolled back: %t)", p.Stage, p.Phase, p.RolledBack)
	}
	return b.String()
}

// decodeProblem turns a non-2xx answer into a *Problem. A body that is not
// Problem JSON (from a proxy, say) still yields one, with the body text as
// the message.
func decodeProblem(method, path string, status int, _ http.Header, body []byte) *Problem {
	p := &Problem{}
	if err := json.Unmarshal(body, p); err != nil || p.Code == "" {
		p = &Problem{Message: strings.TrimSpace(string(body))}
		if len(p.Message) > 512 {
			p.Message = p.Message[:512] + "…"
		}
		if p.Message == "" {
			p.Message = http.StatusText(status)
		}
	}
	p.Status, p.Method, p.Path = status, method, path
	return p
}

// AsProblem returns the *Problem in err's chain, if any.
func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	ok := errors.As(err, &p)
	return p, ok
}

func hasStatus(err error, status int, codes ...string) bool {
	p, ok := AsProblem(err)
	if !ok || p.Status != status {
		return false
	}
	if len(codes) == 0 {
		return true
	}
	for _, c := range codes {
		if p.Code == c {
			return true
		}
	}
	return false
}

// IsNotFound reports a 404.
func IsNotFound(err error) bool { return hasStatus(err, http.StatusNotFound) }

// IsConflict reports a 409 version conflict (If-Match did not match).
func IsConflict(err error) bool { return hasStatus(err, http.StatusConflict, "conflict") }

// IsInUse reports a 409 for a delete of an object others still reference.
func IsInUse(err error) bool { return hasStatus(err, http.StatusConflict, "in_use") }

// IsLocked reports a 423: another change waits for confirmation.
func IsLocked(err error) bool { return hasStatus(err, http.StatusLocked) }

// IsUnauthorized reports a 401: the token is missing, wrong or expired.
func IsUnauthorized(err error) bool { return hasStatus(err, http.StatusUnauthorized) }

// IsForbidden reports a 403: the token lacks a permission.
func IsForbidden(err error) bool { return hasStatus(err, http.StatusForbidden) }
