// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// OpType is what a write does.
type OpType int

// The write operations.
const (
	OpCreate OpType = iota + 1
	OpUpdate
	OpDelete
	// OpPut sends Object to Path, a sub-resource such as
	// credentials/<id>/value, and answers with the object it changed.
	OpPut
)

func (t OpType) String() string {
	switch t {
	case OpCreate:
		return "create"
	case OpUpdate:
		return "update"
	case OpDelete:
		return "delete"
	case OpPut:
		return "put"
	}
	return fmt.Sprintf("OpType(%d)", int(t))
}

// Op is one write to the model.
type Op struct {
	Type OpType
	// Kind is the kind's URL path segment, such as filter-rules.
	Kind string
	// ID is the object's id. For a create it may be set by the caller.
	ID string
	// Object is the body of a create or update.
	Object Object
	// IfMatch is the version an update or delete is based on.
	IfMatch Version
	// Path is the API path below /api/v1 that an OpPut goes to, and
	// Method its HTTP method (default PUT). Such a call may answer without
	// an object (204): then WriteOutcome.Object is nil.
	Path   string
	Method string
}

// WriteOutcome is what Write did.
type WriteOutcome struct {
	// Object and Version are the object as stored, for create and update.
	Object  Object
	Version Version
	// Index is the change's index in the configuration log.
	Index int64
	// Confirmed is true when the change waited for confirmation and Write
	// confirmed it; false when it was applied directly.
	Confirmed bool
}

// LockBackoff is how Write waits while another actor's change is pending:
// Initial, doubling up to Max, until the context's deadline.
type LockBackoff struct {
	Initial, Max time.Duration
	// NoDeadline bounds the wait when the context has no deadline.
	NoDeadline time.Duration
}

// DefaultLockBackoff is 1 s, 2 s, 4 s, ... capped at 15 s.
var DefaultLockBackoff = LockBackoff{Initial: time.Second, Max: 15 * time.Second, NoDeadline: 20 * time.Minute}

// Write applies op and confirms it (commit-confirm). Writes are serialized
// per Client, so the provider never runs into its own pending change.
//
//   - Applied directly (Testudo-Applied-Directly): done.
//   - Pending (Testudo-Pending: n): Write checks GET /apply and confirms
//     only when the pending change is n, its own. It never confirms
//     another actor's change.
//   - 423: another actor's change is pending. Write releases the lock,
//     backs off and tries again until the context's deadline.
//   - 502 stage_failed: Testudo rolled back already; nothing is pending.
//   - A failed confirm: Write rolls its own change back once, best effort.
//     If that fails too, Testudo rolls it back by itself at the deadline
//     in Testudo-Confirm-By.
func (c *Client) Write(ctx context.Context, op Op) (*WriteOutcome, error) {
	if _, ok := ctx.Deadline(); !ok && c.lockBackoff.NoDeadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.lockBackoff.NoDeadline)
		defer cancel()
	}

	wait := c.lockBackoff.Initial
	start := time.Now()
	for {
		out, err := c.writeOnce(ctx, op)
		if err == nil {
			return out, nil
		}
		if !IsLocked(err) {
			return nil, err
		}
		p, _ := AsProblem(err)
		if serr := c.sleep(ctx, wait); serr != nil {
			return nil, &LockedError{Pending: p.Pending, Waited: time.Since(start), Err: p}
		}
		wait = min(wait*2, c.lockBackoff.Max)
	}
}

// writeOnce takes the write lock, sends op and settles it.
func (c *Client) writeOnce(ctx context.Context, op Op) (*WriteOutcome, error) {
	select {
	case c.writeSem <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for the provider's other writes: %w", ctx.Err())
	}
	defer func() { <-c.writeSem }()

	// Once sent, a write is seen through: cancelling it half-way would
	// leave a change applied that the caller neither knows of nor
	// confirms. The HTTP timeout still bounds the request.
	out, wr, err := c.send(context.WithoutCancel(ctx), op)
	if err != nil {
		var p *Problem
		if errors.As(err, &p) && p.Code == "stage_failed" {
			return nil, &StageError{Op: op, Problem: p}
		}
		return nil, err
	}
	out.Index = wr.Index
	if wr.Pending == 0 {
		// Applied directly, or a server that does not hold changes for
		// confirmation: nothing to confirm.
		return out, nil
	}
	if err := c.confirmOwn(ctx, op, wr); err != nil {
		return nil, err
	}
	out.Confirmed = true
	return out, nil
}

func (c *Client) send(ctx context.Context, op Op) (*WriteOutcome, WriteResult, error) {
	objs := c.Objects(op.Kind)
	out := &WriteOutcome{}
	var (
		wr  WriteResult
		err error
	)
	switch op.Type {
	case OpCreate:
		obj := op.Object
		if op.ID != "" {
			obj = withID(obj, op.ID)
		}
		out.Object, out.Version, wr, err = objs.Create(ctx, obj)
	case OpUpdate:
		out.Object, out.Version, wr, err = objs.Update(ctx, op.ID, op.Object, op.IfMatch)
	case OpDelete:
		wr, err = objs.Delete(ctx, op.ID, op.IfMatch)
	case OpPut:
		out.Object, out.Version, wr, err = c.put(ctx, op.Method, op.Path, op.Object)
	default:
		err = fmt.Errorf("unknown write %v", op.Type)
	}
	return out, wr, err
}

func withID(obj Object, id string) Object {
	out := make(Object, len(obj)+1)
	for k, v := range obj {
		out[k] = v
	}
	out["id"] = id
	return out
}

// confirmOwn confirms the pending change wr.Pending, but only if it is
// still the one waiting. The confirm gets its own context bounded by the
// confirmation deadline, so a caller whose context ends right after the
// write still settles the change it made.
func (c *Client) confirmOwn(ctx context.Context, op Op, wr WriteResult) error {
	cctx, cancel := c.settleContext(ctx, wr)
	defer cancel()

	st, err := c.ApplyStatus(cctx)
	if err != nil {
		// Without knowing what is pending, neither confirm nor roll back.
		return &ConfirmError{Op: op, Index: wr.Pending, ConfirmBy: wr.ConfirmBy, Err: fmt.Errorf("reading the pending change: %w", err)}
	}
	switch {
	case st.Pending == nil:
		return &ConfirmError{Op: op, Index: wr.Pending, ConfirmBy: wr.ConfirmBy, Settled: true,
			Err: errors.New("the change is no longer pending: it was confirmed or rolled back by someone else, or its deadline passed")}
	case st.Pending.Index != wr.Pending:
		return &ConfirmError{Op: op, Index: wr.Pending, ConfirmBy: wr.ConfirmBy, Settled: true,
			Err: fmt.Errorf("the pending change is %d by %s, not this one; it is not confirmed", st.Pending.Index, st.Pending.Actor)}
	}

	cerr := c.Confirm(cctx)
	if cerr == nil {
		return nil
	}
	ce := &ConfirmError{Op: op, Index: wr.Pending, ConfirmBy: wr.ConfirmBy, Err: cerr}
	ce.RollbackErr = c.rollbackOwn(cctx, wr.Pending)
	ce.RolledBack = ce.RollbackErr == nil
	return ce
}

// rollbackOwn rolls back change index if it is still the pending one.
func (c *Client) rollbackOwn(ctx context.Context, index int64) error {
	st, err := c.ApplyStatus(ctx)
	if err != nil {
		return fmt.Errorf("reading the pending change: %w", err)
	}
	if st.Pending == nil || st.Pending.Index != index {
		return errors.New("the change is no longer the pending one; nothing was rolled back")
	}
	return c.Rollback(ctx, fmt.Sprintf("terraform-provider-testudo: confirming change %d failed", index))
}

func (c *Client) settleContext(ctx context.Context, wr WriteResult) (context.Context, context.CancelFunc) {
	base := context.WithoutCancel(ctx)
	if !wr.ConfirmBy.IsZero() {
		return context.WithDeadline(base, wr.ConfirmBy)
	}
	return context.WithTimeout(base, 60*time.Second)
}

// LockedError is a write that gave up because another actor's change kept
// waiting for confirmation.
type LockedError struct {
	Pending *Pending
	Waited  time.Duration
	Err     *Problem
}

func (e *LockedError) Error() string {
	if e.Pending == nil {
		return fmt.Sprintf("another change is waiting for confirmation; gave up after %s", e.Waited.Round(time.Second))
	}
	return fmt.Sprintf("change %d by %s is waiting for confirmation until %s; gave up after %s. Confirm or roll it back in Testudo, or raise the operation timeout",
		e.Pending.Index, e.Pending.Actor, e.Pending.Deadline.Format(time.RFC3339), e.Waited.Round(time.Second))
}

func (e *LockedError) Unwrap() error { return e.Err }

// StageError is a write a stage refused while it was applied (502) or
// checked (422). Nothing is left pending.
type StageError struct {
	Op      Op
	Problem *Problem
}

func (e *StageError) Error() string {
	p := e.Problem
	s := fmt.Sprintf("%s %s: stage %s failed in phase %s: %s", e.Op.Type, e.Op.Kind, p.Stage, p.Phase, p.Message)
	switch {
	case p.Status == http.StatusBadGateway && p.RolledBack:
		s += ". Testudo rolled the change back; nothing is pending"
	case p.Status == http.StatusBadGateway:
		s += ". Testudo could not fully roll the change back; check the stage on the firewall"
	default:
		s += ". The change was not applied"
	}
	return s
}

func (e *StageError) Unwrap() error { return e.Problem }

// ConfirmError is a change that was applied but could not be confirmed.
type ConfirmError struct {
	Op        Op
	Index     int64
	ConfirmBy time.Time
	Err       error
	// Settled means the change was no longer pending when Write looked, so
	// Write neither confirmed nor rolled it back.
	Settled bool
	// RolledBack reports whether the best-effort rollback succeeded;
	// RollbackErr says why not.
	RolledBack  bool
	RollbackErr error
}

func (e *ConfirmError) Error() string {
	s := fmt.Sprintf("%s %s: change %d was applied but not confirmed: %v", e.Op.Type, e.Op.Kind, e.Index, e.Err)
	switch {
	case e.Settled:
		s += ". Run terraform refresh to see what Testudo holds now"
	case e.RolledBack:
		s += ". It was rolled back"
	case !e.ConfirmBy.IsZero():
		s += fmt.Sprintf(". Rolling it back failed too (%v); Testudo rolls it back by itself at %s", e.RollbackErr, e.ConfirmBy.Format(time.RFC3339))
	default:
		s += fmt.Sprintf(". Rolling it back failed too (%v); Testudo rolls it back by itself when its confirmation window ends", e.RollbackErr)
	}
	return s
}

func (e *ConfirmError) Unwrap() error { return e.Err }
