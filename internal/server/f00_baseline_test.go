package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
	"github.com/vaibhav/pul/internal/store"
)

// F00 characterization: no external API, credentials or network required.
type baselineConnector struct{ calls int }

func (*baselineConnector) Provider() string { return "baseline" }
func (*baselineConnector) Health(context.Context) error { return nil }
func (*baselineConnector) Operations() []model.Operation {
	return []model.Operation{
		{Name: "test.baseline.read", Provider: "baseline", Domain: "test", Verb: "read", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone},
		{Name: "test.baseline.write", Provider: "baseline", Domain: "test", Verb: "write", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired},
		{Name: "test.baseline.forbidden", Provider: "baseline", Domain: "test", Verb: "forbidden", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone},
	}
}
func (c *baselineConnector) Execute(context.Context, model.ExecutionRequest) (map[string]any, error) {
	c.calls++
	return map[string]any{"fixture": true}, nil
}

func TestF00LegacyExecutionContract(t *testing.T) {
	t.Setenv("PUL_ADMIN_TOKEN", "fixture-admin")
	t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS", "")
	t.Setenv("PUL_REQUIRE_LIVE", "")
	st, err := store.New(filepath.Join(t.TempDir(), "state.json"))
	if err != nil { t.Fatal(err) }
	token := model.GenerateToken()
	if err := st.UpsertApp(model.App{ID: "baseline-app", Status: "active", TokenHash: model.HashToken(token), AllowedOperations: []string{"test.baseline.read", "test.baseline.write"}}); err != nil { t.Fatal(err) }
	c := &baselineConnector{}
	h := New(st, connector.NewRegistry(c)).Handler()
	call := func(path string, payload any, admin bool) (*httptest.ResponseRecorder, model.ExecutionResult) {
		t.Helper()
		b, err := json.Marshal(payload)
		if err != nil { t.Fatal(err) }
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		if admin { req.Header.Set("X-PUL-Admin-Token", "fixture-admin") } else { req.Header.Set("Authorization", "Bearer "+token) }
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var result model.ExecutionResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil { t.Fatalf("invalid response: %v", err) }
		return w, result
	}
	read := model.ExecutionRequest{Operation: "test.baseline.read", Caller: model.Caller{App: "baseline-app"}, Input: map[string]any{"value": "fixture"}, IdempotencyKey: "read-1"}
	w, first := call("/v1/execute", read, false)
	if w.Code != 200 || first.Status != model.ExecCompleted || first.ReceiptID == "" || c.calls != 1 { t.Fatalf("read contract: status=%d result=%+v calls=%d", w.Code, first, c.calls) }
	w, duplicate := call("/v1/execute", read, false)
	if w.Code != 200 || duplicate.ReceiptID != first.ReceiptID || c.calls != 1 { t.Fatal("duplicate dispatched or changed receipt") }

	denied := read
	denied.Operation = "test.baseline.forbidden"
	denied.IdempotencyKey = "deny-1"
	w, refused := call("/v1/execute", denied, false)
	if w.Code != 403 || refused.ReceiptID == "" || c.calls != 1 { t.Fatal("denied call dispatched or lacked receipt") }

	write := read
	write.Operation = "test.baseline.write"
	write.IdempotencyKey = "write-1"
	w, pending := call("/v1/execute", write, false)
	if w.Code != 202 || pending.Status != model.ExecApprovalRequired || pending.ApprovalID == "" || c.calls != 1 { t.Fatal("write was not held for approval") }
	w, completed := call("/v1/approvals/"+pending.ApprovalID+"/approve", nil, true)
	if w.Code != 200 || completed.Status != model.ExecCompleted || completed.ReceiptID != pending.ReceiptID || c.calls != 2 { t.Fatal("approval did not execute exactly one fixture call") }

	// Legacy MCP-style HTTP endpoints, not protocol conformance.
	list := httptest.NewRecorder()
	discovery:=httptest.NewRequest(http.MethodGet,"/mcp/tools",nil);discovery.Header.Set("X-PUL-App","baseline-app");discovery.Header.Set("Authorization","Bearer "+token);h.ServeHTTP(list,discovery)
	if list.Code != 200 || !strings.Contains(list.Body.String(), "test_baseline_read") { t.Fatal("legacy discovery contract changed") }
	w, legacy := call("/mcp/call", map[string]any{"tool":"test_baseline_read", "caller":map[string]any{"app":"baseline-app"}, "input":map[string]any{"value":"fixture"}, "idempotencyKey":"read-1"}, false)
	if w.Code != 200 || legacy.ReceiptID != first.ReceiptID || c.calls != 2 { t.Fatal("legacy bridge did not share idempotency") }
}
