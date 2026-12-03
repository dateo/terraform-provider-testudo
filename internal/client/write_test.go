// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeTestudo models the parts of commit-confirm Write relies on: a write
// opens a pending change, others get 423 until it is confirmed or rolled
// back, and confirm/rollback act on whatever is pending.
type fakeTestudo struct {
	mu       sync.Mutex
	index    int64
	pending  *Pending
	direct   bool // writes are applied directly
	requests []string

	// Hooks to inject failures; nil means normal behaviour.
	onWrite   func(w http.ResponseWriter, r *http.Request) bool // true: handled
	onStatus  func(w http.ResponseWriter) bool
	onConfirm func(w http.ResponseWriter) bool
	// inflight counts concurrent writes, to prove serialization.
	inflight, maxInflight atomic.Int32
}

func (f *fakeTestudo) log(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
}

func (f *fakeTestudo) calls(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeTestudo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.log(r)
	switch {
	case r.URL.Path == "/api/v1/apply" && r.Method == http.MethodGet:
		if f.onStatus != nil && f.onStatus(w) {
			return
		}
		f.mu.Lock()
		st := ApplyStatus{Index: f.index, Pending: f.pending}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(st)
	case r.URL.Path == "/api/v1/apply/confirm":
		if f.onConfirm != nil && f.onConfirm(w) {
			return
		}
		f.settle(w)
	case r.URL.Path == "/api/v1/apply/rollback":
		f.settle(w)
	default:
		f.write(w, r)
	}
}

func (f *fakeTestudo) settle(w http.ResponseWriter) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending == nil {
		writeProblem(w, http.StatusConflict, `{"error":"nothing_pending","message":"no change is waiting for confirmation"}`)
		return
	}
	f.pending = nil
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeTestudo) write(w http.ResponseWriter, r *http.Request) {
	if n := f.inflight.Add(1); n > f.maxInflight.Load() {
		f.maxInflight.Store(n)
	}
	defer f.inflight.Add(-1)
	time.Sleep(2 * time.Millisecond) // widen the window for overlapping writes

	if f.onWrite != nil && f.onWrite(w, r) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending != nil {
		b, _ := json.Marshal(map[string]any{"error": "pending", "message": "a change is waiting", "pending": f.pending})
		writeProblem(w, http.StatusLocked, string(b))
		return
	}
	f.index++
	if f.direct {
		w.Header().Set("Testudo-Applied-Directly", fmt.Sprint(f.index))
	} else {
		f.pending = &Pending{Index: f.index, Actor: "terraform", Deadline: time.Now().Add(time.Minute).UTC().Truncate(time.Second)}
		w.Header().Set("Testudo-Pending", fmt.Sprint(f.index))
		w.Header().Set("Testudo-Confirm-By", f.pending.Deadline.Format(time.RFC3339))
	}
	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var obj map[string]any
	_ = json.NewDecoder(r.Body).Decode(&obj)
	w.Header().Set("ETag", fmt.Sprintf(`"%d"`, f.index))
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(obj)
}

// lockedBy makes the fake hold a change by another actor.
func (f *fakeTestudo) lockedBy(actor string, index int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.index = index
	f.pending = &Pending{Index: index, Actor: actor, Deadline: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
}

func newWriteClient(t *testing.T, f *fakeTestudo) *Client {
	t.Helper()
	c := newTestClient(t, f.ServeHTTP)
	c.lockBackoff = LockBackoff{Initial: time.Millisecond, Max: 4 * time.Millisecond, NoDeadline: time.Minute}
	return c
}

var createZone = Op{Type: OpCreate, Kind: "zones", ID: "z1", Object: Object{"name": "lan"}}

func TestWriteAppliedDirectly(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{direct: true}
	c := newWriteClient(t, f)
	out, err := c.Write(context.Background(), createZone)
	if err != nil {
		t.Fatal(err)
	}
	if out.Confirmed || out.Index != 1 || out.Version != 1 || out.Object["id"] != "z1" {
		t.Errorf("outcome %+v", out)
	}
	if f.calls("GET /api/v1/apply") != 0 || f.calls("POST /api/v1/apply/confirm") != 0 {
		t.Errorf("settled a direct change: %v", f.requests)
	}
}

func TestWritePendingIsConfirmed(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	c := newWriteClient(t, f)
	for _, op := range []Op{
		createZone,
		{Type: OpUpdate, Kind: "zones", ID: "z1", Object: Object{"name": "lan2"}, IfMatch: 1},
		{Type: OpDelete, Kind: "zones", ID: "z1", IfMatch: 2},
	} {
		out, err := c.Write(context.Background(), op)
		if err != nil {
			t.Fatalf("%s: %v", op.Type, err)
		}
		if !out.Confirmed {
			t.Errorf("%s: not confirmed", op.Type)
		}
	}
	want := []string{
		"POST /api/v1/zones", "GET /api/v1/apply", "POST /api/v1/apply/confirm",
		"PUT /api/v1/zones/z1", "GET /api/v1/apply", "POST /api/v1/apply/confirm",
		"DELETE /api/v1/zones/z1", "GET /api/v1/apply", "POST /api/v1/apply/confirm",
	}
	if strings.Join(f.requests, "|") != strings.Join(want, "|") {
		t.Errorf("requests\n got %q\nwant %q", f.requests, want)
	}
}

func TestWriteLockedThenSucceeds(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	f.lockedBy("alice", 41)
	c := newWriteClient(t, f)
	var sleeps []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		if len(sleeps) == 3 {
			// alice confirms her change.
			f.mu.Lock()
			f.pending = nil
			f.mu.Unlock()
		}
		return nil
	}
	c.lockBackoff = DefaultLockBackoff
	out, err := c.Write(context.Background(), createZone)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Confirmed || out.Index != 42 {
		t.Errorf("outcome %+v", out)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if fmt.Sprint(sleeps) != fmt.Sprint(want) {
		t.Errorf("backoff %v, want %v", sleeps, want)
	}
}

func TestWriteBackoffIsCapped(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	f.lockedBy("alice", 1)
	c := newWriteClient(t, f)
	c.lockBackoff = DefaultLockBackoff
	var sleeps []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		if len(sleeps) == 7 {
			return context.DeadlineExceeded
		}
		return nil
	}
	_, err := c.Write(context.Background(), createZone)
	var le *LockedError
	if !errors.As(err, &le) {
		t.Fatalf("err %v", err)
	}
	want := "[1s 2s 4s 8s 15s 15s 15s]"
	if fmt.Sprint(sleeps) != want {
		t.Errorf("backoff %v, want %s", sleeps, want)
	}
}

func TestWriteLockedUntilDeadline(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	f.lockedBy("alice", 41)
	c := newWriteClient(t, f)
	c.sleep = sleepCtx
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err := c.Write(ctx, createZone)
	var le *LockedError
	if !errors.As(err, &le) {
		t.Fatalf("err %v", err)
	}
	if !IsLocked(err) {
		t.Error("LockedError does not unwrap to the 423 Problem")
	}
	if le.Pending == nil || le.Pending.Actor != "alice" || !strings.Contains(err.Error(), "change 41 by alice") {
		t.Errorf("error does not name the pending actor: %v", err)
	}
	if f.calls("POST /api/v1/zones") < 2 {
		t.Errorf("not retried: %v", f.requests)
	}
	if f.calls("POST /api/v1/apply/") != 0 {
		t.Errorf("settled another actor's change: %v", f.requests)
	}
}

func TestWriteStageFailed(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{onWrite: func(w http.ResponseWriter, _ *http.Request) bool {
		writeProblem(w, http.StatusBadGateway, `{"error":"stage_failed","message":"nft: syntax error","stage":"nftables","phase":"apply","rolled_back":true}`)
		return true
	}}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	var se *StageError
	if !errors.As(err, &se) {
		t.Fatalf("err %v", err)
	}
	for _, s := range []string{"stage nftables", "phase apply", "rolled the change back", "nothing is pending"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error lacks %q: %v", s, err)
		}
	}
	if f.calls("GET /api/v1/apply") != 0 || f.calls("POST /api/v1/apply/") != 0 {
		t.Errorf("settled after a 502: %v", f.requests)
	}
}

func TestWriteStageFailedNotRolledBack(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{onWrite: func(w http.ResponseWriter, _ *http.Request) bool {
		writeProblem(w, http.StatusBadGateway, `{"error":"stage_failed","message":"x","stage":"kea","phase":"rollback","rolled_back":false}`)
		return true
	}}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	if err == nil || !strings.Contains(err.Error(), "could not fully roll the change back") {
		t.Fatalf("err %v", err)
	}
}

func TestWriteConfirmFailsAndRollsBack(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{onConfirm: func(w http.ResponseWriter) bool {
		writeProblem(w, http.StatusInternalServerError, `{"error":"internal","message":"internal error"}`)
		return true
	}}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	var ce *ConfirmError
	if !errors.As(err, &ce) {
		t.Fatalf("err %v", err)
	}
	if !ce.RolledBack || ce.Index != 1 {
		t.Errorf("confirm error %+v", ce)
	}
	if f.calls("POST /api/v1/apply/rollback") != 1 {
		t.Errorf("rollbacks: %v", f.requests)
	}
	if f.pending != nil {
		t.Error("change still pending")
	}
}

func TestWriteConfirmAndRollbackFail(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	var statusCalls atomic.Int32
	f.onStatus = func(w http.ResponseWriter) bool {
		// The first status check (before confirm) works; the one before
		// the rollback does not.
		if statusCalls.Add(1) == 1 {
			return false
		}
		writeProblem(w, http.StatusInternalServerError, `{"error":"internal","message":"internal error"}`)
		return true
	}
	f.onConfirm = func(w http.ResponseWriter) bool {
		writeProblem(w, http.StatusInternalServerError, `{"error":"internal","message":"internal error"}`)
		return true
	}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	var ce *ConfirmError
	if !errors.As(err, &ce) || ce.RolledBack {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(err.Error(), "Testudo rolls it back by itself at "+ce.ConfirmBy.Format(time.RFC3339)) {
		t.Errorf("error does not give the deadline: %v", err)
	}
	if f.calls("POST /api/v1/apply/rollback") != 0 {
		t.Errorf("rolled back without knowing what is pending: %v", f.requests)
	}
}

func TestWriteNeverConfirmsAnotherIndex(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	f.onStatus = func(w http.ResponseWriter) bool {
		// Between our write and the status check, our change was settled
		// and bob's is pending now.
		_ = json.NewEncoder(w).Encode(ApplyStatus{Index: 2, Pending: &Pending{Index: 2, Actor: "bob"}})
		return true
	}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	var ce *ConfirmError
	if !errors.As(err, &ce) || !ce.Settled {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(err.Error(), "2 by bob") {
		t.Errorf("error %v", err)
	}
	if f.calls("POST /api/v1/apply/") != 0 {
		t.Errorf("settled bob's change: %v", f.requests)
	}
}

func TestWritePendingVanished(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	f.onStatus = func(w http.ResponseWriter) bool {
		_, _ = io.WriteString(w, `{"index":1,"pending":null}`)
		return true
	}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), createZone)
	var ce *ConfirmError
	if !errors.As(err, &ce) || !ce.Settled || !strings.Contains(err.Error(), "terraform refresh") {
		t.Fatalf("err %v", err)
	}
	if f.calls("POST /api/v1/apply/") != 0 {
		t.Errorf("settled: %v", f.requests)
	}
}

func TestWriteConfirmOutlivesCallerContext(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	ctx, cancel := context.WithCancel(context.Background())
	f.onWrite = func(http.ResponseWriter, *http.Request) bool {
		// The caller gives up while the write is answered; the change it
		// made must still be confirmed, not left to roll back.
		defer cancel()
		return false
	}
	c := newWriteClient(t, f)
	if _, err := c.Write(ctx, createZone); err != nil {
		t.Fatal(err)
	}
	if f.calls("POST /api/v1/apply/confirm") != 1 {
		t.Errorf("requests %v", f.requests)
	}
}

func TestWritesAreSerialized(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	c := newWriteClient(t, f)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			op := Op{Type: OpCreate, Kind: "filter-rules", ID: fmt.Sprintf("r%d", i), Object: Object{}}
			if _, err := c.Write(context.Background(), op); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if f.maxInflight.Load() != 1 {
		t.Errorf("%d writes overlapped", f.maxInflight.Load())
	}
	if f.calls("POST /api/v1/apply/confirm") != 20 || f.pending != nil {
		t.Errorf("confirms %d, pending %v", f.calls("POST /api/v1/apply/confirm"), f.pending)
	}
	// The provider never ran into its own pending change.
	if f.calls("POST /api/v1/filter-rules") != 20 {
		t.Errorf("writes %d, want 20 (no 423 retries)", f.calls("POST /api/v1/filter-rules"))
	}
}

func TestWriteConflictPassesThrough(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{onWrite: func(w http.ResponseWriter, _ *http.Request) bool {
		writeProblem(w, http.StatusConflict, `{"error":"conflict","message":"stale","current_version":3,"diff":[{"field":"name","yours":"a","current":"b"}]}`)
		return true
	}}
	c := newWriteClient(t, f)
	_, err := c.Write(context.Background(), Op{Type: OpUpdate, Kind: "zones", ID: "z1", Object: Object{}, IfMatch: 2})
	if !IsConflict(err) {
		t.Fatalf("err %v", err)
	}
}

func TestWritePutIsConfirmed(t *testing.T) {
	t.Parallel()
	f := &fakeTestudo{}
	c := newWriteClient(t, f)
	out, err := c.Write(context.Background(), Op{Type: OpPut, Kind: "credentials", ID: "c1", Path: "credentials/c1/value", Object: Object{"value": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Confirmed || out.Version == 0 {
		t.Errorf("outcome %+v", out)
	}
	want := []string{"PUT /api/v1/credentials/c1/value", "GET /api/v1/apply", "POST /api/v1/apply/confirm"}
	if strings.Join(f.requests, "|") != strings.Join(want, "|") {
		t.Errorf("requests %q", f.requests)
	}
}

func TestWritePostWithoutAnswer(t *testing.T) {
	t.Parallel()
	var got string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	out, err := c.Write(context.Background(), Op{Type: OpPut, Method: http.MethodPost, Kind: "users", ID: "u1", Path: "users/u1/password", Object: Object{"password": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "POST /api/v1/users/u1/password" || out.Object != nil || out.Confirmed {
		t.Errorf("request %q, outcome %+v", got, out)
	}
}
