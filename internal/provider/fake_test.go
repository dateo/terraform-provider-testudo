// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI is an in-memory Testudo for unit tests of the generated
// resources: CRUD per kind with versions and If-Match, commit-confirm, and
// the zero values the real server leaves out (omitempty).
type fakeAPI struct {
	t       *testing.T
	mu      sync.Mutex
	objects map[string]map[string]map[string]any // path segment -> id -> object
	index   int64
	pending int64
	// writes counts writes per method, to check that a step changed nothing.
	writes map[string]int
	// secrets are credentials' values, as the node's secret store holds
	// them: never in the objects.
	secrets map[string]string
}

func newFakeAPI(t *testing.T) (*fakeAPI, *httptest.Server) {
	t.Helper()
	f := &fakeAPI{t: t, objects: map[string]map[string]map[string]any{}, writes: map[string]int{}, secrets: map[string]string{}}
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

// fakeRev keeps an object's revision. Testudo sends it as the ETag and as
// the body's version, except for a kind with a version field of its own
// (snmp_profile's v3 or v2c), which shadows it in the body.
const fakeRev = "\x00rev"

// alwaysSent are fields the real server sends even when empty.
var alwaysSent = map[string]bool{"id": true, "name": true, "scope": true, fakeRev: true, "created_at": true, "updated_at": true}

// fakeKinds are the model kinds of the path segments, as Testudo names them
// in used_by.
var fakeKinds = map[string]string{"zones": "zone", "aliases": "alias", "filter-rules": "filter_rule"}

// fakeMatchFields are model.Match lists: Testudo reads a plain string as a
// reference and always answers with objects ({"ref": ...}).
var fakeMatchFields = []string{"from_addresses", "to_addresses", "services"}

// fakeSecretFields are secrets Testudo holds: it answers with the mask, keeps
// the stored value when an update sends the mask, and clears it when an
// update leaves it out (model.KeepMaskedSecrets).
var fakeSecretFields = []string{"key_ref", "preshared_ref", "psk", "client_secret_ref"}

// fakeIssuedChain is the chain POST /pki/issue answers in the fake.
const fakeIssuedChain = "-----BEGIN CERTIFICATE-----\nZmFrZQ==\n-----END CERTIFICATE-----\n"

// fakeTunnelKey is what POST /wg/tunnel-key answers in the fake.
const fakeTunnelKeyRef, fakeTunnelPublicKey = "wg-key-fake-1", "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="

// fakeRefFields are reference fields, for in_use on delete.
var fakeRefFields = []string{"from_zones", "to_zones", "members", "from_addresses", "to_addresses"}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer test" {
		problem(w, 401, "unauthorized", "authentication required")
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	switch {
	case p == "whoami":
		may := map[string]any{}
		// Every kind, also those served as data sources only.
		for _, nd := range generatedDataSources {
			if od, ok := nd().(*objectDataSource); ok {
				may[od.kind.TypeName] = map[string]any{"view": true, "create": true, "delete": true}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "terraform", "permissions": []string{"*:write"}, "may": may})
		return
	case p == "apply" && r.Method == http.MethodGet:
		var pend any
		if f.pending != 0 {
			pend = map[string]any{"index": f.pending, "actor": "terraform", "deadline": time.Now().Add(time.Minute).Format(time.RFC3339)}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"index": f.index, "pending": pend})
		return
	case (p == "pki/issue" || p == "pki/import") && r.Method == http.MethodPost:
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		ref := fmt.Sprintf("pki-key-%d", len(f.secrets)+1)
		out := map[string]any{"key_ref": ref, "not_after": time.Now().Add(90 * 24 * time.Hour).UTC().Format(time.RFC3339)}
		if p == "pki/issue" {
			out["source"], out["domains"], out["chain_pem"] = "internal_ca", in["domains"], fakeIssuedChain
		} else {
			key, _ := in["key_pem"].(string)
			if key == "" || in["chain_pem"] == nil {
				problem(w, 400, "bad_request", "give chain_pem and key_pem")
				return
			}
			f.secrets[ref] = key
			// Testudo reads the names from the certificate: here on purpose
			// not the configured ones, to show that the configuration wins.
			out["source"], out["chain_pem"], out["domains"] = "import", in["chain_pem"], []any{"from-the-certificate.example.org"}
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(out)
		return
	case p == "oidc/client-secret" && r.Method == http.MethodPost:
		// The secret store only: not a change of the model.
		var in struct {
			Secret string `json:"secret"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || strings.TrimSpace(in.Secret) == "" {
			problem(w, 400, "bad_request", "give the secret")
			return
		}
		ref := fmt.Sprintf("oidc-%d", len(f.secrets)+1)
		f.secrets[ref] = strings.TrimSpace(in.Secret)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"client_secret_ref": ref})
		return
	case p == "wg/tunnel-key" && r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"key_ref": fakeTunnelKeyRef, "public_key": fakeTunnelPublicKey})
		return
	case p == "apply/confirm":
		if f.pending == 0 {
			problem(w, 409, "nothing_pending", "no change is waiting for confirmation")
			return
		}
		f.pending = 0
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if uid, ok := strings.CutPrefix(p, "users/"); ok && strings.HasSuffix(uid, "/password") && r.Method == http.MethodPost {
		// Not a change of the model: the secret store only, no pending.
		uid = strings.TrimSuffix(uid, "/password")
		if _, ok := f.objects["users"][uid]; !ok {
			problem(w, 404, "not_found", "no such user")
			return
		}
		var in struct {
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.secrets[uid] = in.Password
		f.writes["POST password"]++
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if cid, ok := strings.CutPrefix(p, "credentials/"); ok && strings.HasSuffix(cid, "/value") && r.Method == http.MethodPut {
		f.putValue(w, r, strings.TrimSuffix(cid, "/value"))
		return
	}
	seg, id, hasID := strings.Cut(p, "/")
	objs := f.objects[seg]
	if objs == nil {
		objs = map[string]map[string]any{}
		f.objects[seg] = objs
	}
	if r.Method != http.MethodGet && f.pending != 0 {
		problem(w, 423, "pending", "a change is waiting for confirmation")
		return
	}

	switch {
	case r.Method == http.MethodGet && !hasID:
		out := []map[string]any{}
		q := r.URL.Query().Get("q")
		for _, o := range objs {
			if q == "" || strings.Contains(q, fmt.Sprint(o["name"])) {
				out = append(out, masked(o))
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodGet:
		o, ok := objs[id]
		if !ok {
			problem(w, 404, "not_found", "no such object")
			return
		}
		f.answer(w, 200, o)
	case r.Method == http.MethodPost:
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		id, _ := in["id"].(string)
		if id == "" {
			problem(w, 422, "invalid", "id missing")
			return
		}
		// Testudo's alias rules (model.Alias.Rules): an fqdn entry must
		// be a DNS name with a dot, reported per entry.
		if seg == "aliases" && in["type"] == "fqdn" {
			entries, _ := in["entries"].([]any)
			for i, e := range entries {
				if s, _ := e.(string); !strings.Contains(s, ".") {
					b, _ := json.Marshal(map[string]any{"error": "invalid", "message": "invalid alias", "fields": []any{map[string]any{
						"field": fmt.Sprintf("entries[%d]", i), "rule": "alias_fqdn", "value": s,
						"message": s + " is not valid: expected a DNS name such as phone.example.org for a fqdn list"}}})
					w.WriteHeader(422)
					_, _ = w.Write(b)
					return
				}
			}
		}
		if in["name"] == "invalid" {
			b, _ := json.Marshal(map[string]any{"error": "invalid", "message": "invalid", "fields": []any{map[string]any{"field": "name", "rule": "objname", "message": "is not allowed"}}})
			w.WriteHeader(422)
			_, _ = w.Write(b)
			return
		}
		if _, ok := in["password"]; ok && seg == "users" {
			problem(w, 400, "bad_request", `model: decode user: json: unknown field "password"`)
			return
		}
		if _, ok := in["secret"]; ok && seg == "oidc-providers" {
			problem(w, 400, "bad_request", `model: decode oidc_provider: json: unknown field "secret"`)
			return
		}
		if seg == "credentials" {
			// The value is write-only: Testudo keeps it in the secret
			// store and the object only says that it is set.
			if v, ok := in["value"].(string); ok && v != "" {
				in["value_set"], in["set_at"] = true, time.Now().UTC().Format(time.RFC3339Nano)
				if f.secrets != nil {
					f.secrets[id] = v
				}
			}
			delete(in, "value")
		}
		if f.scopeProblem(w, seg, in) || f.groupProblem(w, seg, in) || f.accessProblem(w, seg, in) {
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		in[fakeRev], in["created_at"], in["updated_at"], in["created_by"] = 1, now, now, "terraform"
		objs[id] = f.store(in)
		f.commit(w)
		f.writes["POST"]++
		f.answer(w, 201, objs[id])
	case r.Method == http.MethodPut:
		cur, ok := objs[id]
		if !ok {
			problem(w, 404, "not_found", "no such object")
			return
		}
		if !f.ifMatch(w, r, cur) {
			return
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if _, ok := in["password"]; ok && seg == "users" {
			problem(w, 400, "bad_request", `model: decode user: json: unknown field "password"`)
			return
		}
		if _, ok := in["secret"]; ok && seg == "oidc-providers" {
			problem(w, 400, "bad_request", `model: decode oidc_provider: json: unknown field "secret"`)
			return
		}
		if _, ok := in["value"]; ok && seg == "credentials" {
			// Testudo decodes an update strictly: the value is not a field.
			problem(w, 400, "bad_request", `model: decode credential: json: unknown field "value"`)
			return
		}
		if seg == "credentials" {
			in["value_set"], in["set_at"] = cur["value_set"], cur["set_at"]
		}
		for _, f := range fakeSecretFields {
			if in[f] == "********" {
				in[f] = cur[f]
			}
		}
		if f.scopeProblem(w, seg, in) || f.groupProblem(w, seg, in) {
			return
		}
		in[fakeRev] = toInt(cur[fakeRev]) + 1
		in["created_at"], in["created_by"] = cur["created_at"], cur["created_by"]
		in["updated_at"] = time.Now().UTC().Format(time.RFC3339)
		objs[id] = f.store(in)
		f.commit(w)
		f.writes["PUT"]++
		f.answer(w, 200, objs[id])
	case r.Method == http.MethodDelete:
		cur, ok := objs[id]
		if !ok {
			problem(w, 404, "not_found", "no such object")
			return
		}
		if !f.ifMatch(w, r, cur) {
			return
		}
		if users := f.usedBy(id); len(users) > 0 {
			b, _ := json.Marshal(map[string]any{"error": "in_use", "message": "still referenced", "used_by": users})
			w.WriteHeader(409)
			_, _ = w.Write(b)
			return
		}
		delete(objs, id)
		f.commit(w)
		f.writes["DELETE"]++
		w.WriteHeader(http.StatusNoContent)
	default:
		problem(w, 405, "bad_request", "method")
	}
}

// scopeProblem answers 422 inconsistent, as Testudo's checks do, when a
// scope names a site or node the model does not hold.
func (f *fakeAPI) scopeProblem(w http.ResponseWriter, kind string, in map[string]any) bool {
	scope, _ := in["scope"].(string)
	seg := map[string]string{"node": "cluster-nodes", "site": "sites"}
	field := "scope"
	level, id, ok := strings.Cut(scope, ":")
	if node, isRef := in["node"].(string); isRef && kind == "fence-devices" {
		// A reference to a node is its bare id, not the scope form.
		field, level, id, ok = "node", "node", node, true
	}
	if !ok || seg[level] == "" {
		return false
	}
	if _, exists := f.objects[seg[level]][id]; exists {
		return false
	}
	ref := map[string]string{"node": "cluster_node", "site": "site"}[level]
	msg := fmt.Sprintf("references %s %s, which does not exist", ref, id)
	b, _ := json.Marshal(map[string]any{"error": "inconsistent", "message": "model is inconsistent: " + msg,
		"problems": []any{map[string]any{"kind": kind, "id": in["id"], "name": in["name"], "field": field, "message": msg}}})
	w.WriteHeader(422)
	_, _ = w.Write(b)
	return true
}

// groupProblem answers 422 inconsistent, as Testudo does, when a route or
// policy route names a gateway group no gateway belongs to.
func (f *fakeAPI) groupProblem(w http.ResponseWriter, kind string, in map[string]any) bool {
	group, _ := in["gateway_group"].(string)
	if group == "" || (kind != "routes" && kind != "policy-routes") {
		return false
	}
	for _, g := range f.objects["gateways"] {
		if g["group"] == group {
			return false
		}
	}
	msg := fmt.Sprintf("no gateway belongs to group %q", group)
	b, _ := json.Marshal(map[string]any{"error": "inconsistent", "message": "model is inconsistent: " + msg,
		"problems": []any{map[string]any{"kind": kind, "id": in["id"], "name": in["name"], "field": "gateway_group", "message": msg}}})
	w.WriteHeader(422)
	_, _ = w.Write(b)
	return true
}

// accessProblem answers 422 like Testudo's access-resource rules: a target
// host is reached by a virtual address, unless the resource has names.
func (f *fakeAPI) accessProblem(w http.ResponseWriter, kind string, in map[string]any) bool {
	if kind != "access-resources" || in["target_host"] == nil || in["target_host"] == "" || in["reach"] != "direct" || in["names"] != nil {
		return false
	}
	b, _ := json.Marshal(map[string]any{"error": "invalid", "message": "invalid", "fields": []any{map[string]any{
		"field": "reach", "rule": "virtual", "message": "a target host is reached by a virtual address; give the resource a name or set reach to virtual"}}})
	w.WriteHeader(422)
	_, _ = w.Write(b)
	return true
}

// store drops zero values, as the server's omitempty does, and turns Match
// entries into the object form.
func (f *fakeAPI) store(in map[string]any) map[string]any {
	for _, field := range fakeMatchFields {
		entries, _ := in[field].([]any)
		for i, e := range entries {
			if s, ok := e.(string); ok {
				entries[i] = map[string]any{"ref": s}
			}
		}
	}
	out := map[string]any{}
	for k, v := range in {
		if alwaysSent[k] || !isZero(v) {
			out[k] = v
		}
	}
	if _, ok := out["scope"]; !ok {
		out["scope"] = "global"
	}
	return out
}

func (f *fakeAPI) ifMatch(w http.ResponseWriter, r *http.Request, cur map[string]any) bool {
	h := strings.Trim(r.Header.Get("If-Match"), `"`)
	if h == "" {
		problem(w, 428, "precondition_required", "If-Match with the object version is required")
		return false
	}
	if v, _ := strconv.ParseInt(h, 10, 64); v != toInt(cur[fakeRev]) {
		b, _ := json.Marshal(map[string]any{"error": "conflict", "message": "the object changed", "current_version": cur[fakeRev],
			"diff": []any{map[string]any{"field": "description", "yours": nil, "current": cur["description"]}}})
		w.WriteHeader(409)
		_, _ = w.Write(b)
		return false
	}
	return true
}

func (f *fakeAPI) usedBy(id string) []map[string]any {
	var out []map[string]any
	for seg, objs := range f.objects {
		for oid, o := range objs {
			for _, field := range fakeRefFields {
				refs, _ := o[field].([]any)
				for _, ref := range refs {
					if m, ok := ref.(map[string]any); ok {
						ref = m["ref"]
					}
					if ref == id {
						out = append(out, map[string]any{"kind": fakeKinds[seg], "id": oid, "name": o["name"], "field": field})
					}
				}
			}
		}
	}
	return out
}

// commit opens a pending change, as a change that reaches the kernel does.
func (f *fakeAPI) commit(w http.ResponseWriter) {
	f.index++
	f.pending = f.index
	w.Header().Set("Testudo-Pending", strconv.FormatInt(f.index, 10))
	w.Header().Set("Testudo-Confirm-By", time.Now().Add(time.Minute).UTC().Format(time.RFC3339))
}

func (f *fakeAPI) answer(w http.ResponseWriter, status int, o map[string]any) {
	w.Header().Set("ETag", fmt.Sprintf(`"%d"`, toInt(o[fakeRev])))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(masked(o))
}

// masked is an object as Testudo answers it: secrets replaced by the mask.
func masked(o map[string]any) map[string]any {
	out := make(map[string]any, len(o))
	for k, v := range o {
		out[k] = v
	}
	delete(out, fakeRev)
	if _, own := o["version"]; !own {
		out["version"] = o[fakeRev]
	}
	for _, f := range fakeSecretFields {
		if s, ok := out[f].(string); ok && s != "" {
			out[f] = "********"
		}
	}
	return out
}

// stored returns the object of seg named name as the fake holds it,
// secrets included.
func (f *fakeAPI) stored(seg, name string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.objects[seg] {
		if o["name"] == name {
			return o
		}
	}
	return nil
}

// putValue is PUT /credentials/{id}/value: the value goes into the secret
// store, the credential records that it is set, as one pending change.
func (f *fakeAPI) putValue(w http.ResponseWriter, r *http.Request, id string) {
	if f.pending != 0 {
		problem(w, 423, "pending", "a change is waiting for confirmation")
		return
	}
	cur, ok := f.objects["credentials"][id]
	if !ok {
		problem(w, 404, "not_found", "the credential does not exist")
		return
	}
	var in struct {
		Value string `json:"value"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.Value == "" {
		problem(w, 422, "invalid", "a value is needed")
		return
	}
	f.secrets[id] = in.Value
	cur["value_set"], cur["set_at"] = true, time.Now().UTC().Format(time.RFC3339Nano)
	cur[fakeRev] = toInt(cur[fakeRev]) + 1
	f.commit(w)
	f.writes["PUT value"]++
	f.answer(w, 200, cur)
}

// addNode puts a cluster node into the fake's model, for objects scoped to
// it.
func (f *fakeAPI) addNode(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.objects["cluster-nodes"] == nil {
		f.objects["cluster-nodes"] = map[string]map[string]any{}
	}
	f.objects["cluster-nodes"][id] = map[string]any{"id": id, "name": "node-" + id[:8], fakeRev: 1, "scope": "global"}
}

// edit changes an object behind Terraform's back.
func (f *fakeAPI) edit(seg, name string, change func(map[string]any)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.objects[seg] {
		if o["name"] == name {
			change(o)
			o[fakeRev] = toInt(o[fakeRev]) + 1
			return
		}
	}
	f.t.Fatalf("no %s named %s", seg, name)
}

func (f *fakeAPI) count(seg string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects[seg])
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	}
	return 0
}

func problem(w http.ResponseWriter, status int, code, msg string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": code, "message": msg})
}
