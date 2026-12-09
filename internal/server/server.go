package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/agsgate"
	"github.com/vaibhav/pul/internal/model"
	"github.com/vaibhav/pul/internal/policy"
)

type StoreAPI interface {
	CreateApp(model.App) (bool, error)
	UpsertApp(model.App) error
	GetApp(string) (model.App, bool)
	ListApps() []model.App
	SaveReceipt(model.Receipt) error
	GetReceipt(string) (model.Receipt, bool)
	ReserveIdempotency(appID, key, receiptID, operation, inputHash string) (model.Receipt, bool, error)
	ReceiptForIdempotency(appID, key string) (model.Receipt, bool)
	ListReceipts() []model.Receipt
	SaveApproval(model.ApprovalRequest) error
	SaveApprovalAndReceipt(model.ApprovalRequest, model.Receipt) error
	UpdateApprovalAndReceipt(model.ApprovalRequest, model.Receipt) error
	GetApproval(string) (model.ApprovalRequest, bool)
	ListApprovals() []model.ApprovalRequest
	DecideApproval(id, status, by string) (model.ApprovalRequest, error)
}

type Server struct {
	st  StoreAPI
	reg *connector.Registry
}

func New(st StoreAPI, reg *connector.Registry) *Server { return &Server{st: st, reg: reg} }
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /v1/apps", s.createApp)
	mux.HandleFunc("GET /v1/apps", s.listApps)
	mux.HandleFunc("POST /v1/apps/", s.mutateApp)
	mux.HandleFunc("GET /v1/connectors", s.listConnectors)
	mux.HandleFunc("GET /v1/connectors/", s.connectorHealth)
	mux.HandleFunc("GET /v1/operations", s.listOps)
	mux.HandleFunc("GET /v1/operations/", s.getOp)
	mux.HandleFunc("POST /v1/execute", s.execute)
	mux.HandleFunc("GET /v1/receipts", s.listReceipts)
	mux.HandleFunc("GET /v1/receipts/", s.getReceipt)
	mux.HandleFunc("GET /v1/approvals", s.listApprovals)
	mux.HandleFunc("POST /v1/approvals/", s.decideApproval)
	mux.HandleFunc("GET /mcp/tools", s.mcpTools)
	mux.HandleFunc("POST /mcp/call", s.mcpCall)
	mux.HandleFunc("GET /admin", s.adminIndex)
	return cors(logging(mux))
}

func cors(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	raw := strings.TrimSpace(os.Getenv("PUL_CORS_ORIGINS"))
	if raw == "" {
		raw = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173"
	}
	allowAll := false
	for _, origin := range strings.Split(raw, ",") {
		origin = strings.TrimSpace(origin)
		if origin == "*" {
			allowAll = true
			continue
		}
		if origin != "" {
			allowed[origin] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (allowAll || allowed[origin]) {
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-PUL-App-Token, X-PUL-App, X-PUL-Admin-Token, X-Request-ID")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			if origin != "" && !(allowAll || allowed[origin]) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("x-request-id")
		if id == "" {
			id = fmt.Sprintf("req_%d", time.Now().UnixNano())
		}
		w.Header().Set("x-request-id", id)
		next.ServeHTTP(w, r)
		slog.Info("request", "requestId", id, "method", r.Method, "path", r.URL.Path, "durationMs", time.Since(start).Milliseconds())
	})
}
func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	write(w, 200, map[string]any{"status": "ok", "providers": s.reg.Providers(), "version": "v1-dev"})
}
func publicApp(a model.App) model.App {
	a.TokenHash = ""
	return a
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeAdmin(r); !ok {
		write(w, 401, map[string]string{"error": reason})
		return
	}
	var a model.App
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if a.ID == "" {
		a.ID = "app_" + strings.ToLower(strings.ReplaceAll(a.Name, " ", "_"))
	}
	if a.Environment == "" {
		a.Environment = "local"
	}
	if a.Status == "" {
		a.Status = "active"
	}
	if a.AllowedOperations == nil {
		a.AllowedOperations = []string{}
	}
	if a.DeniedOperations == nil {
		a.DeniedOperations = []string{}
	}
	if a.ApprovalRequired == nil {
		a.ApprovalRequired = []string{}
	}
	token := ""
	a.TokenHash = ""
	if a.TokenHash == "" {
		token = model.GenerateToken()
		a.TokenHash = model.HashToken(token)
	}
	created, err := s.st.CreateApp(a)
	if err != nil {
		write(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if !created {
		write(w, http.StatusConflict, map[string]string{"error": "application id already exists"})
		return
	}
	write(w, 201, model.AppRegistrationResponse{App: publicApp(a), Token: token, Note: "Store this token securely. It is shown only once and is required as Bearer token for /v1/execute."})
}
func (s *Server) mutateApp(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/v1/apps/")
	parts := strings.Split(p, "/")
	if len(parts) != 3 {
		write(w, 400, map[string]string{"error": "expected /v1/apps/{id}/allow|deny|approval-required/{operation}"})
		return
	}
	app, ok := s.st.GetApp(parts[0])
	if !ok {
		write(w, 404, map[string]string{"error": "app not found"})
		return
	}
	if ok, reason := s.authorizeAdmin(r); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	op := parts[2]
	switch parts[1] {
	case "allow":
		app.AllowedOperations = appendUnique(app.AllowedOperations, op)
		app.DeniedOperations = remove(app.DeniedOperations, op)
	case "deny":
		app.DeniedOperations = appendUnique(app.DeniedOperations, op)
	case "approval-required":
		app.ApprovalRequired = appendUnique(app.ApprovalRequired, op)
	default:
		write(w, 400, map[string]string{"error": "unsupported app mutation"})
		return
	}
	if err := s.st.UpsertApp(app); err != nil {
		write(w, 500, map[string]string{"error": err.Error()})
		return
	}
	write(w, 200, publicApp(app))
}
func appendUnique(xs []string, x string) []string {
	for _, v := range xs {
		if v == x {
			return xs
		}
	}
	return append(xs, x)
}
func remove(xs []string, x string) []string {
	out := []string{}
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}
func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeAdmin(r); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	apps := s.st.ListApps()
	for i := range apps {
		apps[i] = publicApp(apps[i])
	}
	write(w, 200, apps)
}
func (s *Server) listConnectors(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, p := range s.reg.Providers() {
		c, _ := s.reg.Connector(p)
		out = append(out, map[string]any{"provider": p, "operations": len(c.Operations())})
	}
	write(w, 200, out)
}
func (s *Server) connectorHealth(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/v1/connectors/")
	c, ok := s.reg.Connector(p)
	if !ok {
		write(w, 404, map[string]string{"error": "connector not found"})
		return
	}
	if err := c.Health(r.Context()); err != nil {
		write(w, 503, map[string]string{"status": "down", "error": err.Error()})
		return
	}
	write(w, 200, map[string]string{"provider": p, "status": "ok"})
}
func (s *Server) listOps(w http.ResponseWriter, r *http.Request) { write(w, 200, s.reg.Operations()) }
func (s *Server) getOp(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/v1/operations/")
	if op, ok := findOp(s.reg.Operations(), name); ok {
		write(w, 200, op)
		return
	}
	write(w, 404, map[string]string{"error": "operation not found"})
}
func findOp(ops []model.Operation, name string) (model.Operation, bool) {
	for _, o := range ops {
		if o.Name == name {
			return o, true
		}
	}
	return model.Operation{}, false
}
func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	var req model.ExecutionRequest
    body, err := io.ReadAll(http.MaxBytesReader(w,r.Body,1<<20))
    if err != nil || json.Unmarshal(body,&req)!=nil {
        write(w,400,map[string]string{"error":"invalid execution body"})
        return
    }
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	if ok, reason := s.authorizeExecution(r, req.Caller.App); !ok {
		receiptID := fmt.Sprintf("rec_%d", time.Now().UnixNano())
		req.IdempotencyKey = "" // rejected requests must not claim or overwrite a reservation
		s.saveReceipt(receiptID, req, model.Operation{Name: req.Operation}, model.PolicyDecision{Decision: "deny", Reason: reason}, model.ExecFailed, "", reason, started, "none")
		write(w, http.StatusUnauthorized, model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: reason})
		return
	}
	ctx:=r.Context()
    if s.isBankingSandbox(req.Operation) {
        app,exists:=s.st.GetApp(req.Caller.App)
        grant,err:=agsgate.Verify(r.Header.Get("X-AGS-Execution-Grant"),body,req,started)
        if !exists || app.TokenHash=="" || err!=nil {
            reason:="AGS signed execution grant required"
            id:=fmt.Sprintf("rec_%d",time.Now().UnixNano())
            req.IdempotencyKey="" // no reservation before signature verification
            s.saveReceipt(id,req,model.Operation{Name:req.Operation},model.PolicyDecision{Decision:"deny",Reason:reason},model.ExecFailed,"",reason,started,"none")
            write(w,403,model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,Error:reason})
            return
        }
        ctx=agsgate.WithVerifiedGrant(ctx,grant)
    }
    res, code := s.executeWithIdempotency(ctx, req, started)
	write(w, code, res)
}

func (s *Server) isBankingSandbox(operation string) bool {
    op,ok:=findOp(s.reg.Operations(),operation)
    return strings.HasPrefix(operation,"banking.revolut.") || strings.HasPrefix(operation,"banking.starling.") || (ok && (op.Provider=="revolut" || op.Provider=="starling"))
}
func (s *Server) executeWithIdempotency(ctx context.Context, req model.ExecutionRequest, started time.Time) (model.ExecutionResult, int) {
    // The dedicated banking app is never a generic tool executor.
    if bankApp:=os.Getenv("PUL_AGS_BANKING_APP");bankApp!="" && req.Caller.App==bankApp && !s.isBankingSandbox(req.Operation) {
        reason:="banking application is restricted to the selected sandbox"
        req.IdempotencyKey=""
        id:=fmt.Sprintf("rec_%d",time.Now().UnixNano())
        s.saveReceipt(id,req,model.Operation{Name:req.Operation},model.PolicyDecision{Decision:"deny",Reason:reason},model.ExecFailed,"",reason,started,"none")
        return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,Error:reason},403
    }

	if s.isBankingSandbox(req.Operation) {
        if _,ok:=agsgate.VerifiedGrant(ctx);!ok {
            reason:="AGS signed execution grant required"
            id:=fmt.Sprintf("rec_%d",time.Now().UnixNano())
            req.IdempotencyKey="" // no reservation before signature verification
            s.saveReceipt(id,req,model.Operation{Name:req.Operation},model.PolicyDecision{Decision:"deny",Reason:reason},model.ExecFailed,"",reason,started,"none")
            return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,Error:reason},403
        }
    }
    receiptID := ""
	if req.IdempotencyKey != "" {
		receiptID = fmt.Sprintf("rec_%d", time.Now().UnixNano())
		requestHash := model.HashInput(req.Input)
		rec, exists, err := s.st.ReserveIdempotency(req.Caller.App, req.IdempotencyKey, receiptID, req.Operation, requestHash)
		if err != nil {
			return model.ExecutionResult{Status: model.ExecFailed, Error: err.Error()}, http.StatusInternalServerError
		}
		if exists {
            if s.isBankingSandbox(req.Operation) {return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:rec.ID,Error:"AGS grant already used"},409}
			if rec.Operation != req.Operation || rec.InputHash != requestHash {
				return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: rec.ID, Error: "idempotency key already used for a different request"}, http.StatusConflict
			}
			code := http.StatusOK
			if rec.ExecutionStatus == model.ExecInProgress || rec.ExecutionStatus == model.ExecApprovalRequired {
				code = http.StatusAccepted
			}
			return model.ExecutionResult{Status: rec.ExecutionStatus, ReceiptID: rec.ID, Error: rec.Error}, code
		}
	}
	return s.executeInternal(ctx, req, "none", started, receiptID)
}
func (s *Server) authorizeExecution(r *http.Request, appID string) (bool, string) {

	app, ok := s.st.GetApp(appID)
	if !ok {
		// Let policy path create the canonical unknown-app receipt/status.
		return true, "app lookup deferred"
	}
	if app.TokenHash == "" {
		if os.Getenv("PUL_ALLOW_LEGACY_TOKENLESS") == "true" {
			return true, "legacy local mode"
		}
		return false, "application has no token"
	}
	token := model.BearerToken(r.Header.Get("Authorization"))
	if token == "" {
		token = r.Header.Get("X-PUL-App-Token")
	}
	if token == "" {
		return false, "missing app token"
	}
	if subtle.ConstantTimeCompare([]byte(model.HashToken(token)), []byte(app.TokenHash)) != 1 {
		return false, "invalid app token"
	}
	return true, "authenticated"
}

func (s *Server) executeInternal(ctx context.Context, req model.ExecutionRequest, forcedApprovalStatus string, started time.Time, existingReceiptID string) (model.ExecutionResult, int) {
	receiptID := existingReceiptID
	if receiptID == "" {
		receiptID = fmt.Sprintf("rec_%d", time.Now().UnixNano())
	}
	op, ok := findOp(s.reg.Operations(), req.Operation)
	if !ok {
		s.saveReceipt(receiptID, req, model.Operation{Name: req.Operation}, model.PolicyDecision{Decision: "deny", Reason: "unknown operation"}, model.ExecFailed, "", "unknown operation", started, "none")
		return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: "unknown operation"}, 404
	}
	app, ok := s.st.GetApp(req.Caller.App)
	if !ok {
		s.saveReceipt(receiptID, req, op, model.PolicyDecision{Decision: "deny", Reason: "unknown app"}, model.ExecFailed, "", "unknown app", started, "none")
		return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: "unknown app"}, 403
	}
	dec := policy.Evaluate(app, op)
	if dec.Decision != "allow" {
		s.saveReceipt(receiptID, req, op, dec, model.ExecFailed, "", dec.Reason, started, "none")
		return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: dec.Reason}, 403
	}
	if s.isBankingSandbox(req.Operation) {
        grant,ok:=agsgate.VerifiedGrant(ctx)
        if !ok || forcedApprovalStatus=="approved" || dec.ApprovalRequired {
            reason:="AGS grant required; local banking approval unavailable"
            s.saveReceipt(receiptID,req,op,model.PolicyDecision{Decision:"deny",Reason:reason},model.ExecFailed,"",reason,started,"none")
            return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:receiptID,Error:reason},403
        }
        dec.Reason="AGS "+grant.Verdict+" decision "+grant.DecisionID
    }
    if dec.ApprovalRequired && forcedApprovalStatus != "approved" {
		approvalID := fmt.Sprintf("apr_%d", time.Now().UnixNano())
		apr := model.ApprovalRequest{ID: approvalID, ReceiptID: receiptID, Operation: req.Operation, App: req.Caller.App, Agent: req.Caller.Agent, User: req.Caller.User, Input: req.Input, IdempotencyKey: req.IdempotencyKey, Status: "pending", CreatedAt: time.Now().UTC()}
		rec := s.buildReceipt(receiptID, req, op, dec, model.ExecApprovalRequired, "approval pending", "", started, "pending")
		if err := s.st.SaveApprovalAndReceipt(apr, rec); err != nil {
			return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: err.Error()}, 500
		}
		return model.ExecutionResult{Status: model.ExecApprovalRequired, ReceiptID: receiptID, ApprovalID: approvalID}, 202
	}
	c, _ := s.reg.ConnectorForOperation(req.Operation)
	out, err := c.Execute(ctx, req)
	if err != nil {
		s.saveReceipt(receiptID, req, op, dec, model.ExecFailed, "", err.Error(), started, forcedApprovalStatus)
		return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: err.Error()}, 500
	}
	if os.Getenv("PUL_REQUIRE_LIVE") == "true" && (out["mode"] == "dry_run" || out["mode"] == "catalog_only" || out["mode"] == "synthetic_sandbox") {
		reason := "provider execution is not live"
		s.saveReceipt(receiptID, req, op, dec, model.ExecFailed, "", reason, started, forcedApprovalStatus)
		return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: reason}, 503
	}
	s.saveReceipt(receiptID, req, op, dec, model.ExecCompleted, summary(out), "", started, forcedApprovalStatus)
	return model.ExecutionResult{Status: model.ExecCompleted, ReceiptID: receiptID, Output: out}, 200
}
func summary(out map[string]any) string {
	if digest, ok := out["responseSha256"].(string); ok {
		b, _ := json.Marshal(map[string]any{"provider": out["provider"], "mode": out["mode"], "responseSha256": digest, "retrievedAt": out["retrievedAt"], "statusCode": out["statusCode"]})
		return string(b)
	}
	b, _ := json.Marshal(out)
	if len(b) > 220 {
		return string(b[:220]) + "..."
	}
	return string(b)
}
func (s *Server) buildReceipt(id string, req model.ExecutionRequest, op model.Operation, dec model.PolicyDecision, status model.ExecutionStatus, outSummary, errMsg string, started time.Time, approvalStatus string) model.Receipt {
	if approvalStatus == "" {
		approvalStatus = "none"
	}
	return model.Receipt{ID: id, Timestamp: time.Now().UTC(), App: req.Caller.App, Agent: req.Caller.Agent, User: req.Caller.User, Operation: req.Operation, Risk: op.Risk, PolicyDecision: dec.Decision, PolicyReason: dec.Reason, ApprovalStatus: approvalStatus, ExecutionStatus: status, IdempotencyKey: req.IdempotencyKey, InputHash: model.HashInput(req.Input), OutputSummary: outSummary, Error: errMsg, DurationMs: time.Since(started).Milliseconds()}
}
func (s *Server) saveReceipt(id string, req model.ExecutionRequest, op model.Operation, dec model.PolicyDecision, status model.ExecutionStatus, outSummary, errMsg string, started time.Time, approvalStatus string) {
	_ = s.st.SaveReceipt(s.buildReceipt(id, req, op, dec, status, outSummary, errMsg, started, approvalStatus))
}
func (s *Server) listReceipts(w http.ResponseWriter, r *http.Request) {
	receipts := s.st.ListReceipts()
	appID := strings.TrimSpace(r.URL.Query().Get("app"))
	if appID == "" {
		if ok, reason := s.authorizeAdmin(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": reason})
			return
		}
		write(w, 200, receipts)
		return
	}
	if ok, reason := s.authorizeExecution(r, appID); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	filtered := make([]model.Receipt, 0)
	for _, receipt := range receipts {
		if receipt.App == appID {
			filtered = append(filtered, receipt)
		}
	}
	write(w, 200, filtered)
}
func (s *Server) getReceipt(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/v1/receipts/")
	if rec, ok := s.st.GetReceipt(id); ok {
		appID := strings.TrimSpace(r.Header.Get("X-PUL-App"))
		if appID == "" {
			if allowed, reason := s.authorizeAdmin(r); !allowed {
				write(w, http.StatusUnauthorized, map[string]string{"error": reason})
				return
			}
		} else {
			if appID != rec.App {
				write(w, http.StatusForbidden, map[string]string{"error": "receipt belongs to another app"})
				return
			}
			if allowed, reason := s.authorizeExecution(r, appID); !allowed {
				write(w, http.StatusUnauthorized, map[string]string{"error": reason})
				return
			}
		}
		write(w, 200, rec)
		return
	}
	write(w, 404, map[string]string{"error": "not found"})
}
func (s *Server) listApprovals(w http.ResponseWriter, r *http.Request) {
	approvals := s.st.ListApprovals()
	appID := strings.TrimSpace(r.URL.Query().Get("app"))
	if appID == "" {
		if ok, reason := s.authorizeAdmin(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": reason})
			return
		}
		write(w, 200, approvals)
		return
	}
	if ok, reason := s.authorizeExecution(r, appID); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	filtered := make([]model.ApprovalRequest, 0)
	for _, approval := range approvals {
		if approval.App == appID {
			filtered = append(filtered, approval)
		}
	}
	write(w, 200, filtered)
}
func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/v1/approvals/")
	parts := strings.Split(p, "/")
	if len(parts) != 2 {
		write(w, 400, map[string]string{"error": "expected /v1/approvals/{id}/approve|reject"})
		return
	}
	_, found := s.st.GetApproval(parts[0])
	if !found {
		write(w, 404, map[string]string{"error": "approval not found"})
		return
	}
	if ok, reason := s.authorizeAdmin(r); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	status := "approved"
	if parts[1] == "reject" {
		status = "rejected"
	} else if parts[1] != "approve" {
		write(w, 400, map[string]string{"error": "invalid decision"})
		return
	}
	a, err := s.st.DecideApproval(parts[0], status, "cli-or-api-user")
	if err != nil {
		write(w, 404, map[string]string{"error": err.Error()})
		return
	}
	if status == "rejected" {
		req := model.ExecutionRequest{Operation: a.Operation, Input: a.Input, Caller: model.Caller{App: a.App, Agent: a.Agent, User: a.User}, IdempotencyKey: a.IdempotencyKey}
		rec := s.buildReceipt(a.ReceiptID, req, model.Operation{Name: a.Operation}, model.PolicyDecision{Decision: "allow", Reason: "approval rejected"}, model.ExecRejected, "", "approval rejected", time.Now(), "rejected")
		_ = s.st.UpdateApprovalAndReceipt(a, rec)
		write(w, 200, map[string]string{"status": status})
		return
	}
	req := model.ExecutionRequest{Operation: a.Operation, Input: a.Input, Caller: model.Caller{App: a.App, Agent: a.Agent, User: a.User}, IdempotencyKey: a.IdempotencyKey}
	res, code := s.executeInternal(r.Context(), req, "approved", time.Now(), a.ReceiptID)
	if rec, ok := s.st.GetReceipt(a.ReceiptID); ok {
		if res.Status == model.ExecCompleted {
			a.Status = "executed"
		} else {
			a.Status = "failed_after_approval"
		}
		_ = s.st.UpdateApprovalAndReceipt(a, rec)
	}
	write(w, code, res)
}

type mcpCallRequest struct {
	Tool           string         `json:"tool"`
	Input          map[string]any `json:"input"`
	Caller         model.Caller   `json:"caller"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
}

func (s *Server) mcpTools(w http.ResponseWriter, r *http.Request) {
	tools := []map[string]any{}
	for _, op := range s.reg.Operations() {
		tools = append(tools, map[string]any{
			"name":          strings.ReplaceAll(op.Name, ".", "_"),
			"operation":     op.Name,
			"description":   op.Description,
			"risk":          op.Risk,
			"requiredInput": op.RequiredInput,
		})
	}
	write(w, 200, map[string]any{"tools": tools})
}
func (s *Server) mcpCall(w http.ResponseWriter, r *http.Request) {
	var in mcpCallRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	op := strings.ReplaceAll(in.Tool, "_", ".")
	for _, candidate := range s.reg.Operations() {
		if strings.ReplaceAll(candidate.Name, ".", "_") == in.Tool {
			op = candidate.Name
			break
		}
	}
	if in.Caller.App == "" {
		in.Caller.App = r.Header.Get("X-PUL-App")
	}
	req := model.ExecutionRequest{Operation: op, Input: in.Input, Caller: in.Caller, IdempotencyKey: in.IdempotencyKey}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	if ok, reason := s.authorizeExecution(r, req.Caller.App); !ok {
		receiptID := fmt.Sprintf("rec_%d", time.Now().UnixNano())
		req.IdempotencyKey = "" // rejected requests must not claim or overwrite a reservation
		s.saveReceipt(receiptID, req, model.Operation{Name: req.Operation}, model.PolicyDecision{Decision: "deny", Reason: reason}, model.ExecFailed, "", reason, time.Now(), "none")
		write(w, http.StatusUnauthorized, model.ExecutionResult{Status: model.ExecFailed, ReceiptID: receiptID, Error: reason})
		return
	}
	res, code := s.executeWithIdempotency(r.Context(), req, time.Now())
	write(w, code, res)
}

func (s *Server) authorizeAdmin(r *http.Request) (bool, string) {
	expected := strings.TrimSpace(os.Getenv("PUL_ADMIN_TOKEN"))
	if expected == "" {
		return false, "admin API disabled; set PUL_ADMIN_TOKEN"
	}
	got := strings.TrimSpace(r.Header.Get("X-PUL-Admin-Token"))
	if got == "" {
		got = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		return false, "invalid admin token"
	}
	return true, "authenticated"
}

func (s *Server) adminIndex(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeAdmin(r); !ok {
		w.Header().Set("www-authenticate", "PUL token")
		http.Error(w, reason, http.StatusUnauthorized)
		return
	}
	w.Header().Set("content-type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html><head><title>PUL Admin</title><style>body{font-family:system-ui;margin:32px;max-width:1100px}button{margin:2px}.card{border:1px solid #ddd;border-radius:10px;padding:16px;margin:14px 0}pre{background:#111;color:#eee;padding:12px;overflow:auto;border-radius:8px}table{border-collapse:collapse;width:100%%}td,th{border-bottom:1px solid #eee;padding:6px;text-align:left}</style></head><body><h1>PUL Admin</h1><p>Minimal operator console for apps, connectors, operations, approvals and receipts.</p><div class="card"><h2>Runtime</h2><button onclick="load('/health')">Health</button><button onclick="load('/v1/apps')">Apps</button><button onclick="load('/v1/connectors')">Connectors</button><button onclick="load('/v1/operations')">Operations</button><button onclick="load('/v1/approvals')">Approvals</button><button onclick="load('/v1/receipts')">Receipts</button><button onclick="load('/mcp/tools')">MCP Tools</button></div><div class="card"><h2>Approval action</h2><input id="apr" placeholder="approval id"><button onclick="decide('approve')">Approve</button><button onclick="decide('reject')">Reject</button></div><pre id="out">Click a button to load runtime state.</pre><script>async function load(p){let q=new URLSearchParams(location.search);let h={}; if(q.get('token')) h['X-PUL-Admin-Token']=q.get('token'); let r=await fetch(p,{headers:h}); out.textContent=JSON.stringify(await r.json(),null,2)} async function decide(a){let id=document.getElementById('apr').value; if(!id){alert('approval id required');return} let q=new URLSearchParams(location.search);let h={}; if(q.get('token')) h['X-PUL-Admin-Token']=q.get('token'); let r=await fetch('/v1/approvals/'+id+'/'+a,{method:'POST',headers:h}); out.textContent=JSON.stringify(await r.json(),null,2)}</script></body></html>`)
}
