package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vaibhav/pul/connectors/gmail"
	"github.com/vaibhav/pul/connectors/jira"
	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
	"github.com/vaibhav/pul/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS", "true")
	t.Setenv("PUL_ADMIN_TOKEN", "admin-secret")
	st, err := store.New(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return New(st, connector.NewRegistry(jira.New(), gmail.New()))
}

func TestExecuteUnknownAppDeniedWithoutForgedReceipt(t *testing.T) {
	s := newTestServer(t)
	req := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "x"}, Caller: model.Caller{App: "missing"}}
	b, _ := json.Marshal(req)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rr.Code, rr.Body.String())
	}
	if len(s.st.ListReceipts()) != 0 {
		t.Fatalf("unauthenticated caller must not create attributed evidence")
	}
}

func TestExecuteReadAllowedCompletes(t *testing.T) {
	s := newTestServer(t)
	_ = s.st.UpsertApp(model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"email.gmail.search"}})
	req := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "x"}, Caller: model.Caller{App: "app_acos"}}
	b, _ := json.Marshal(req)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestExecuteWriteRequiresApproval(t *testing.T) {
	s := newTestServer(t)
	_ = s.st.UpsertApp(model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"ticket.jira.create"}})
	req := model.ExecutionRequest{Operation: "ticket.jira.create", Input: map[string]any{"summary": "x","project":"FIX","issueType":"Task"}, Caller: model.Caller{App: "app_acos"}}
	b, _ := json.Marshal(req)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rr.Code, rr.Body.String())
	}
	if len(s.st.ListApprovals()) != 1 {
		t.Fatalf("expected approval request")
	}
}

func TestApproveExecutesPendingWrite(t *testing.T) {
	s := newTestServer(t)
	_ = s.st.UpsertApp(model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"ticket.jira.create"}})
	req := model.ExecutionRequest{Operation: "ticket.jira.create", Input: map[string]any{"summary": "x","project":"FIX","issueType":"Task"}, Caller: model.Caller{App: "app_acos"}}
	b, _ := json.Marshal(req)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rr.Code)
	}
	approvals := s.st.ListApprovals()
	if len(approvals) != 1 {
		t.Fatalf("expected one approval")
	}
	rr = httptest.NewRecorder()
	reqAdmin := httptest.NewRequest("POST", "/v1/approvals/"+approvals[0].ID+"/approve", nil)
	reqAdmin.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, reqAdmin)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	rec, ok := s.st.GetReceipt(approvals[0].ReceiptID)
	if !ok {
		t.Fatalf("receipt missing")
	}
	if rec.ExecutionStatus != model.ExecSimulated && rec.ExecutionStatus != model.ExecCompleted {
		t.Fatalf("expected completed or explicitly simulated after approval, got %s", rec.ExecutionStatus)
	}
	if rec.ApprovalStatus != "approved" {
		t.Fatalf("expected approval status approved, got %s", rec.ApprovalStatus)
	}
}

func TestRejectMarksReceiptRejected(t *testing.T) {
	s := newTestServer(t)
	_ = s.st.UpsertApp(model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"ticket.jira.create"}})
	req := model.ExecutionRequest{Operation: "ticket.jira.create", Input: map[string]any{"summary": "x","project":"FIX","issueType":"Task"}, Caller: model.Caller{App: "app_acos"}}
	b, _ := json.Marshal(req)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	approvals := s.st.ListApprovals()
	rr = httptest.NewRecorder()
	reqAdmin := httptest.NewRequest("POST", "/v1/approvals/"+approvals[0].ID+"/reject", nil)
	reqAdmin.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, reqAdmin)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	rec, _ := s.st.GetReceipt(approvals[0].ReceiptID)
	if rec.ExecutionStatus != model.ExecRejected {
		t.Fatalf("expected rejected, got %s", rec.ExecutionStatus)
	}
}

func TestExecuteWithRegisteredTokenRequired(t *testing.T) {
	s := newTestServer(t)
	token := model.GenerateToken()
	_ = s.st.UpsertApp(model.App{ID: "app_secure", Status: "active", TokenHash: model.HashToken(token), AllowedOperations: []string{"email.gmail.search"}})
	req := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "x"}, Caller: model.Caller{App: "app_secure"}}
	b, _ := json.Marshal(req)

	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b)))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d: %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	authed := httptest.NewRequest("POST", "/v1/execute", bytes.NewReader(b))
	authed.Header.Set("Authorization", "Bearer "+token)
	s.Handler().ServeHTTP(rr, authed)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestCORSAllowsConfiguredAgentCraftOrigin(t *testing.T) {
	t.Setenv("PUL_CORS_ORIGINS", "http://localhost:4173")
	s := newTestServer(t)
	req := httptest.NewRequest(http.MethodOptions, "/v1/operations", nil)
	req.Header.Set("Origin", "http://localhost:4173")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:4173" {
		t.Fatalf("unexpected allow origin %q", got)
	}
	if got := rr.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
		t.Fatalf("expected Authorization header, got %q", got)
	}
}

func TestCORSRejectsUnknownOriginPreflight(t *testing.T) {
	t.Setenv("PUL_CORS_ORIGINS", "http://localhost:4173")
	s := newTestServer(t)
	req := httptest.NewRequest(http.MethodOptions, "/v1/operations", nil)
	req.Header.Set("Origin", "https://untrusted.example")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestAppRegistrationDoesNotExposeTokenHash(t *testing.T) {
	s := newTestServer(t)
	body := bytes.NewBufferString(`{"id":"app_agentcraft","name":"AgentCraft"}`)
	rr := httptest.NewRecorder()
	adminReq := httptest.NewRequest(http.MethodPost, "/v1/apps", body)
	adminReq.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, adminReq)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	app, _ := response["app"].(map[string]any)
	if _, exists := app["tokenHash"]; exists {
		t.Fatalf("tokenHash must not be returned: %s", rr.Body.String())
	}
	if token, _ := response["token"].(string); token == "" {
		t.Fatal("one-time token should still be returned")
	}
}

func TestSecureAppMutationRequiresAdminToken(t *testing.T) {
	s := newTestServer(t)
	token := model.GenerateToken()
	_ = s.st.UpsertApp(model.App{ID: "app_secure", Status: "active", TokenHash: model.HashToken(token)})

	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/apps/app_secure/allow/email.gmail.search", bytes.NewBufferString(`{}`)))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d: %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/apps/app_secure/allow/email.gmail.search", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer "+token)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 401 {
		t.Fatalf("app self-grant allowed: %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/apps/app_secure/allow/email.gmail.search", nil)
	req.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("admin grant failed %d", rr.Code)
	}
}

func TestAppScopedReceiptsRequireTokenAndDoNotLeakOtherApps(t *testing.T) {
	s := newTestServer(t)
	token := model.GenerateToken()
	_ = s.st.UpsertApp(model.App{ID: "app_secure", Status: "active", TokenHash: model.HashToken(token)})
	_ = s.st.SaveReceipt(model.Receipt{ID: "rec_own", App: "app_secure", Operation: "email.gmail.search"})
	_ = s.st.SaveReceipt(model.Receipt{ID: "rec_other", App: "app_other", Operation: "email.gmail.search"})

	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/receipts?app=app_secure", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/receipts?app=app_secure", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var receipts []model.Receipt
	if err := json.Unmarshal(rr.Body.Bytes(), &receipts); err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || receipts[0].ID != "rec_own" {
		t.Fatalf("unexpected scoped receipts: %#v", receipts)
	}
}

type blockingConnector struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (b *blockingConnector) Provider() string { return "blocking" }
func (b *blockingConnector) Operations() []model.Operation {
	return []model.Operation{{Name: "test.blocking.read", Domain: "test", Provider: "blocking", Verb: "read", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone}}
}
func (b *blockingConnector) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	b.calls.Add(1)
	select {
	case b.entered <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
		return map[string]any{"ok": true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (b *blockingConnector) Health(context.Context) error { return nil }

func executeRequest(t *testing.T, s *Server, req model.ExecutionRequest) (*httptest.ResponseRecorder, model.ExecutionResult) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/execute", bytes.NewReader(body)))
	var result model.ExecutionResult
	_ = json.Unmarshal(rr.Body.Bytes(), &result)
	return rr, result
}

func TestIdempotencyIsScopedPerApplication(t *testing.T) {
	s := newTestServer(t)
	for _, appID := range []string{"app_a", "app_b"} {
		if err := s.st.UpsertApp(model.App{ID: appID, Status: "active", AllowedOperations: []string{"email.gmail.search"}}); err != nil {
			t.Fatal(err)
		}
	}

	reqA := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "alpha"}, Caller: model.Caller{App: "app_a"}, IdempotencyKey: "shared-key"}
	reqB := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "beta"}, Caller: model.Caller{App: "app_b"}, IdempotencyKey: "shared-key"}

	rrA, resA := executeRequest(t, s, reqA)
	rrB, resB := executeRequest(t, s, reqB)
	if rrA.Code != http.StatusOK || rrB.Code != http.StatusOK {
		t.Fatalf("expected both apps to execute independently, got A=%d %s B=%d %s", rrA.Code, rrA.Body.String(), rrB.Code, rrB.Body.String())
	}
	if resA.ReceiptID == "" || resB.ReceiptID == "" || resA.ReceiptID == resB.ReceiptID {
		t.Fatalf("expected distinct app-scoped receipts, got A=%q B=%q", resA.ReceiptID, resB.ReceiptID)
	}
	if got := len(s.st.ListReceipts()); got != 2 {
		t.Fatalf("expected two receipts, got %d", got)
	}
}

func TestIdempotencyReplaysExactRequestWithinApplication(t *testing.T) {
	s := newTestServer(t)
	if err := s.st.UpsertApp(model.App{ID: "app_a", Status: "active", AllowedOperations: []string{"email.gmail.search"}}); err != nil {
		t.Fatal(err)
	}
	req := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "alpha"}, Caller: model.Caller{App: "app_a"}, IdempotencyKey: "same-request"}

	rr1, res1 := executeRequest(t, s, req)
	rr2, res2 := executeRequest(t, s, req)
	if rr1.Code != http.StatusOK || rr2.Code != http.StatusOK {
		t.Fatalf("expected successful original and replay, got %d and %d", rr1.Code, rr2.Code)
	}
	if res1.ReceiptID == "" || res1.ReceiptID != res2.ReceiptID {
		t.Fatalf("expected replay of same receipt, got %q and %q", res1.ReceiptID, res2.ReceiptID)
	}
	if got := len(s.st.ListReceipts()); got != 1 {
		t.Fatalf("expected one receipt after replay, got %d", got)
	}
}

func TestIdempotencyRejectsDifferentInputWithinApplication(t *testing.T) {
	s := newTestServer(t)
	if err := s.st.UpsertApp(model.App{ID: "app_a", Status: "active", AllowedOperations: []string{"email.gmail.search"}}); err != nil {
		t.Fatal(err)
	}
	first := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "alpha"}, Caller: model.Caller{App: "app_a"}, IdempotencyKey: "reused-key"}
	second := model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "different"}, Caller: model.Caller{App: "app_a"}, IdempotencyKey: "reused-key"}

	rr1, _ := executeRequest(t, s, first)
	rr2, _ := executeRequest(t, s, second)
	if rr1.Code != http.StatusOK {
		t.Fatalf("expected first request to complete, got %d: %s", rr1.Code, rr1.Body.String())
	}
	if rr2.Code != http.StatusConflict {
		t.Fatalf("expected 409 for mismatched idempotent request, got %d: %s", rr2.Code, rr2.Body.String())
	}
	if !strings.Contains(rr2.Body.String(), "different request") {
		t.Fatalf("expected conflict explanation, got %s", rr2.Body.String())
	}
	if got := len(s.st.ListReceipts()); got != 1 {
		t.Fatalf("conflicting request must not create another receipt, got %d", got)
	}
}

func TestConcurrentIdempotentRequestsExecuteConnectorOnce(t *testing.T) {
	t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS", "true")
	st, err := store.New(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	conn := &blockingConnector{entered: make(chan struct{}, 1), release: make(chan struct{})}
	s := New(st, connector.NewRegistry(conn))
	if err := st.UpsertApp(model.App{ID: "app_a", Status: "active", AllowedOperations: []string{"test.blocking.read"}}); err != nil {
		t.Fatal(err)
	}
	req := model.ExecutionRequest{Operation: "test.blocking.read", Input: map[string]any{"value": "same"}, Caller: model.Caller{App: "app_a"}, IdempotencyKey: "concurrent"}

	firstDone := make(chan struct{})
	var firstRR *httptest.ResponseRecorder
	var firstRes model.ExecutionResult
	go func() {
		firstRR, firstRes = executeRequest(t, s, req)
		close(firstDone)
	}()
	<-conn.entered

	secondRR, secondRes := executeRequest(t, s, req)
	if secondRR.Code != http.StatusAccepted {
		t.Fatalf("expected in-progress replay to return 202, got %d: %s", secondRR.Code, secondRR.Body.String())
	}
	if secondRes.Status != model.ExecInProgress {
		t.Fatalf("expected in_progress, got %s", secondRes.Status)
	}

	close(conn.release)
	<-firstDone
	if firstRR.Code != http.StatusOK || firstRes.Status != model.ExecCompleted {
		t.Fatalf("expected first request to complete, got %d: %#v", firstRR.Code, firstRes)
	}
	if firstRes.ReceiptID != secondRes.ReceiptID {
		t.Fatalf("expected both callers to reference same receipt, got %q and %q", firstRes.ReceiptID, secondRes.ReceiptID)
	}
	if calls := conn.calls.Load(); calls != 1 {
		t.Fatalf("connector must execute once, got %d calls", calls)
	}
}

func TestDuplicateAppRegistrationCannotOverwriteIdentity(t *testing.T) {
	s := newTestServer(t)
	body := bytes.NewBufferString(`{"id":"app_fixed","name":"First registration"}`)
	rr := httptest.NewRecorder()
	adminReq := httptest.NewRequest(http.MethodPost, "/v1/apps", body)
	adminReq.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, adminReq)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected first registration to succeed, got %d: %s", rr.Code, rr.Body.String())
	}
	var first model.AppRegistrationResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}

	rr = httptest.NewRecorder()
	adminReq = httptest.NewRequest(http.MethodPost, "/v1/apps", bytes.NewBufferString(`{"id":"app_fixed","name":"Attacker replacement"}`))
	adminReq.Header.Set("X-PUL-Admin-Token", "admin-secret")
	s.Handler().ServeHTTP(rr, adminReq)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected duplicate registration to return 409, got %d: %s", rr.Code, rr.Body.String())
	}
	app, ok := s.st.GetApp("app_fixed")
	if !ok {
		t.Fatal("original app missing")
	}
	if app.Name != "First registration" {
		t.Fatalf("duplicate registration overwrote app: %#v", app)
	}
	if app.TokenHash != model.HashToken(first.Token) {
		t.Fatal("original app token was rotated by duplicate registration")
	}
}

func TestAdminCollectionsAreClosedByDefaultAndTokenProtected(t *testing.T) {
	t.Setenv("PUL_ADMIN_TOKEN", "admin-secret")
	s := newTestServer(t)
	_ = s.st.UpsertApp(model.App{ID: "app_a", Status: "active"})
	_ = s.st.SaveReceipt(model.Receipt{ID: "rec_a", App: "app_a", Timestamp: time.Now().UTC()})
	_ = s.st.SaveApproval(model.ApprovalRequest{ID: "apr_a", App: "app_a", Status: "pending", CreatedAt: time.Now().UTC()})

	for _, path := range []string{"/v1/apps", "/v1/receipts", "/v1/approvals", "/v1/receipts/rec_a", "/admin"} {
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected %s to reject missing admin token, got %d: %s", path, rr.Code, rr.Body.String())
		}

		rr = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-PUL-Admin-Token", "admin-secret")
		s.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected %s to allow admin token, got %d: %s", path, rr.Code, rr.Body.String())
		}
	}
}

func TestSingleReceiptRequiresOwningAppOrAdmin(t *testing.T) {
	t.Setenv("PUL_ADMIN_TOKEN", "admin-secret")
	s := newTestServer(t)
	ownerToken := model.GenerateToken()
	otherToken := model.GenerateToken()
	_ = s.st.UpsertApp(model.App{ID: "owner", Status: "active", TokenHash: model.HashToken(ownerToken)})
	_ = s.st.UpsertApp(model.App{ID: "other", Status: "active", TokenHash: model.HashToken(otherToken)})
	_ = s.st.SaveReceipt(model.Receipt{ID: "rec_owner", App: "owner", Timestamp: time.Now().UTC()})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/receipts/rec_owner", nil)
	req.Header.Set("X-PUL-App", "other")
	req.Header.Set("Authorization", "Bearer "+otherToken)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected non-owner app to be forbidden, got %d: %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v1/receipts/rec_owner", nil)
	req.Header.Set("X-PUL-App", "owner")
	req.Header.Set("Authorization", "Bearer "+ownerToken)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected owner to read receipt, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestMCPCallUsesApplicationScopedIdempotency(t *testing.T) {
	s := newTestServer(t)
	for _, appID := range []string{"mcp_a", "mcp_b"} {
		_ = s.st.UpsertApp(model.App{ID: appID, Status: "active", AllowedOperations: []string{"email.gmail.search"}})
	}
	call := func(appID, query string) (*httptest.ResponseRecorder, model.ExecutionResult) {
		payload := map[string]any{
			"tool":           "email_gmail_search",
			"input":          map[string]any{"query": query},
			"caller":         map[string]any{"app": appID},
			"idempotencyKey": "shared-mcp-key",
		}
		body, _ := json.Marshal(payload)
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/mcp/call", bytes.NewReader(body)))
		var result model.ExecutionResult
		_ = json.Unmarshal(rr.Body.Bytes(), &result)
		return rr, result
	}

	rrA, resA := call("mcp_a", "alpha")
	rrB, resB := call("mcp_b", "beta")
	if rrA.Code != http.StatusOK || rrB.Code != http.StatusOK {
		t.Fatalf("expected MCP calls for separate apps to execute, A=%d %s B=%d %s", rrA.Code, rrA.Body.String(), rrB.Code, rrB.Body.String())
	}
	if resA.ReceiptID == resB.ReceiptID {
		t.Fatalf("MCP idempotency leaked across apps: %s", resA.ReceiptID)
	}

	rrConflict, _ := call("mcp_a", "different")
	if rrConflict.Code != http.StatusConflict {
		t.Fatalf("expected same-app MCP key mismatch to return 409, got %d: %s", rrConflict.Code, rrConflict.Body.String())
	}
}

func TestAppCannotRegisterOrApproveItself(t *testing.T) {
	s := newTestServer(t)
	token := model.GenerateToken()
	_ = s.st.UpsertApp(model.App{ID: "app_test", Status: "active", TokenHash: model.HashToken(token), AllowedOperations: []string{"ticket.jira.create"}})
	for _, path := range []string{"/v1/apps", "/v1/apps/app_test/allow/api.rest.post"} {
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"name":"rogue"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("privilege escalation %s: %d", path, w.Code)
		}
	}
	body := `{"operation":"ticket.jira.create","caller":{"app":"app_test"},"input":{"summary":"test","project":"FIX","issueType":"Task"}}`
	r := httptest.NewRequest("POST", "/v1/execute", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("expected pending approval: %d", w.Code)
	}
	a := s.st.ListApprovals()[0]
	r = httptest.NewRequest("POST", "/v1/approvals/"+a.ID+"/approve", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("self approval: %d", w.Code)
	}
	saved, _ := s.st.GetApproval(a.ID)
	if saved.Status != "pending" {
		t.Fatal("approval changed")
	}
}
func TestStrictLiveRejectsDryRun(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("PUL_REQUIRE_LIVE", "true")
	t.Setenv("PUL_CONNECTOR_GMAIL_TOKEN", "")
	_ = s.st.UpsertApp(model.App{ID: "app_test", Status: "active", AllowedOperations: []string{"email.gmail.search"}})
	w, result := executeRequest(t, s, model.ExecutionRequest{Operation: "email.gmail.search", Caller: model.Caller{App: "app_test"}, Input: map[string]any{"query": "fixture"}})
	if w.Code != 503 || result.Status != model.ExecFailed {
		t.Fatalf("false success %d %v", w.Code, result)
	}
}
func TestTokenlessAppDeniedByDefault(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS", "")
	_ = s.st.UpsertApp(model.App{ID: "legacy", Status: "active", AllowedOperations: []string{"email.gmail.search"}})
	w, _ := executeRequest(t, s, model.ExecutionRequest{Operation: "email.gmail.search", Caller: model.Caller{App: "legacy"}})
	if w.Code != 401 {
		t.Fatalf("tokenless access allowed: %d", w.Code)
	}
}
