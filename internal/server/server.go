package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"sync"
	"io"
	"errors"
	"bytes"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/connections"
	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/signedevidence"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/telemetry"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/recording"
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
 ReceiptEvents(string)([]model.ReceiptEvent,error)
 PruneReceipts(time.Time)(int,error)
	SaveApproval(model.ApprovalRequest) error
	SaveApprovalAndReceipt(model.ApprovalRequest, model.Receipt) error
	UpdateApprovalAndReceipt(model.ApprovalRequest, model.Receipt) error
	GetApproval(string) (model.ApprovalRequest, bool)
	ListApprovals() []model.ApprovalRequest
	DecideApproval(id, status, by string) (model.ApprovalRequest, error)
 ClaimApproval(expected,next model.ApprovalRequest,receipt model.Receipt)error
}

type Server struct {
 federation *federation.Node
 federationDeliver func(context.Context,string,federation.SignedDelegation,json.RawMessage)error // configured only at startup
 federationExecution bool
 fixtures *fixtures.Catalog
 recordings *recording.Store
 evidenceSigner *signedevidence.Signer
 telemetry *telemetry.Buffer
	st  StoreAPI
	reg *connector.Registry
	connections *connections.Manager
	requireNamed bool
 approvalBuild string
 shutdown func()
	appMutation sync.Mutex
	limitMu sync.Mutex
	window time.Time
	requests int
}

func New(st StoreAPI, reg *connector.Registry) *Server { return &Server{st: st, reg: reg,approvalBuild:approvalBuildIdentity,telemetry:telemetry.New(1024,15*time.Minute)} }
// NewWithConnections enables named-credential enforcement in the actual runtime.
// New remains available for fixture and legacy embedding compatibility.
func NewWithConnections(st StoreAPI,reg *connector.Registry,manager *connections.Manager)*Server{
 s:=New(st,reg);s.connections=manager;s.requireNamed=true;return s
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
 mux.HandleFunc("GET /ready",s.ready)
 if s.federation!=nil{
  mux.HandleFunc("GET /v1/federation/identity",s.federationControl)
  mux.HandleFunc("POST /v1/federation/peers/{id}/{action}",s.federationControl)
  if s.federationExecution{mux.HandleFunc("GET /v1/federation/executions/{id}/status",s.reconcileFederation)}
 }
 mux.HandleFunc("GET /v1/federation/executions/{id}/envelope",s.exportFederationEnvelope)
 mux.HandleFunc("GET /v1/doctor",s.doctor)
 mux.HandleFunc("POST /v1/runtime/stop",s.stopRuntime)
 mux.HandleFunc("POST /v1/config/validate",s.validateConfig)
 mux.HandleFunc("POST /v1/config/plan",s.planConfig)
 mux.HandleFunc("POST /v1/config/apply",s.applyConfig)
 mux.HandleFunc("GET /v1/config/export",s.exportConfig)
 mux.HandleFunc("GET /v1/config/events",s.configEvents)
	mux.HandleFunc("POST /v1/apps", s.createApp)
	mux.HandleFunc("GET /v1/apps", s.listApps)
	mux.HandleFunc("POST /v1/apps/", s.mutateApp)
	mux.HandleFunc("POST /v1/oauth/github/start",s.beginGitHubOAuth)
	mux.HandleFunc("GET /v1/oauth/github/callback",s.githubOAuthCallback)
	mux.HandleFunc("GET /v1/connections",s.listConnections)
	mux.HandleFunc("POST /v1/connections",s.createConnection)
	mux.HandleFunc("POST /v1/connections/",s.mutateConnection)
	mux.HandleFunc("GET /v1/connectors", s.listConnectors)
	mux.HandleFunc("GET /v1/connectors/", s.connectorHealth)
	mux.HandleFunc("GET /v1/operations", s.listOps)
 mux.HandleFunc("GET /v1/search",s.searchOperations)
 mux.HandleFunc("GET /v1/catalog",s.browseCatalog)
 mux.HandleFunc("GET /v1/describe/",s.describeOperation)
 mux.HandleFunc("GET /v1/snippet/",s.snippetOperation)
 mux.HandleFunc("GET /v1/connector-collisions",s.connectorCollisions)
	mux.HandleFunc("GET /v1/operations/", s.getOp)
	mux.HandleFunc("POST /v1/execute", s.execute)
 mux.HandleFunc("GET /v1/executions/",s.executionStatus)
 mux.HandleFunc("POST /v1/executions/{id}/cancel",s.cancelExecution)
	mux.HandleFunc("GET /v1/receipts", s.listReceipts)
 mux.HandleFunc("GET /v1/receipts/export",s.exportReceipts)
 mux.HandleFunc("POST /v1/receipts/prune",s.pruneReceipts)
 mux.HandleFunc("GET /v1/diagnostics",s.diagnostics)
 mux.HandleFunc("GET /v1/evidence/signed",s.signedEvidence)
 mux.HandleFunc("GET /v1/evidence/attestation/{id}",s.executionAttestation)
 mux.HandleFunc("GET /v1/evidence/history/{id}",s.executionHistory)
 mux.HandleFunc("GET /v1/telemetry",s.exportTelemetry)
	mux.HandleFunc("GET /v1/receipts/", s.getReceipt)
	mux.HandleFunc("GET /v1/approvals", s.listApprovals)
	mux.HandleFunc("POST /v1/approvals/", s.decideApproval)
	mux.HandleFunc("GET /mcp/tools", s.mcpTools)
	mux.HandleFunc("POST /mcp/call", s.mcpCall)
	mux.HandleFunc("GET /admin", s.adminIndex)
	return s.boundRequests(cors(logging(mux)))
}

// Fixed-memory, process-wide admission limit. Not a distributed DoS boundary.
const maxRequestBody = 1 << 20
const requestsPerSecond = 256

func (s *Server) boundRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.limitMu.Lock()
		now := time.Now()
		if now.Sub(s.window) >= time.Second {
			s.window, s.requests = now, 0
		}
		if s.requests >= requestsPerSecond {
			s.limitMu.Unlock()
			w.Header().Set("Retry-After", "1")
			write(w, http.StatusTooManyRequests, map[string]string{"error":"request admission limit"})
			return
		}
		s.requests++
		s.limitMu.Unlock()
		if r.ContentLength > maxRequestBody {
			write(w, http.StatusRequestEntityTooLarge, map[string]string{"error":"request too large"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeRequest(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			write(w, http.StatusRequestEntityTooLarge, map[string]string{"error":"request too large"})
		} else {
			write(w, http.StatusBadRequest, map[string]string{"error":"invalid request body"})
		}
		return false
	}
	if err:=validateExecutionJSON(body);err!=nil {write(w,http.StatusBadRequest,map[string]string{"error":"ambiguous or unsupported JSON"});return false}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(v); err != nil {
		write(w, http.StatusBadRequest, map[string]string{"error":"invalid JSON"})
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		write(w, http.StatusBadRequest, map[string]string{"error":"unexpected trailing JSON"})
		return false
	}
	return true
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
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  start:=time.Now()
  id:="req_"+model.GenerateToken()
  w.Header().Set("x-request-id",id)
  next.ServeHTTP(w,r)
  // Never log untrusted path, query, headers, payload, or caller-supplied ID.
  // ServeMux.Pattern is a registered route, not the concrete request URL.
  route:=r.Pattern;if route==""{route="unmatched"}
  slog.Info("request","requestId",id,"route",route,"durationMs",time.Since(start).Milliseconds())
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
	s.appMutation.Lock();defer s.appMutation.Unlock()
	var a model.App
	if !decodeRequest(w, r, &a) {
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
	if err:=policy.ValidateRules(a.PolicyRules,s.reg.Operations());err!=nil{write(w,400,map[string]string{"error":err.Error()});return}
 a.ConfigProject="";a.ConfigProfile="";a.ConnectorLocks=nil
 a.PolicyRevision=1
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
	w.Header().Set("Cache-Control", "no-store")
	write(w, 201, model.AppRegistrationResponse{App: publicApp(a), Token: token, Note: "Store this token securely. It is shown only once and is required as Bearer token for /v1/execute."})
}
func (s *Server) mutateApp(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeAdmin(r); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	s.appMutation.Lock()
	defer s.appMutation.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/v1/apps/")
	parts := strings.Split(p, "/")
	if len(parts) == 2 && (parts[1] == "rotate" || parts[1] == "revoke") {
		app, ok := s.st.GetApp(parts[0])
		if !ok {
			write(w, 404, map[string]string{"error":"app not found"})
			return
		}
		token := ""
		if parts[1] == "rotate" {
			token = model.GenerateToken()
			app.TokenHash = model.HashToken(token)
			app.Status = "active"
		} else {
			app.TokenHash = ""
			app.Status = "revoked"
		}
		app.PolicyRevision++
 if err := s.st.UpsertApp(app); err != nil {
			write(w, 500, map[string]string{"error":"credential update failed"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		write(w, 200, model.AppRegistrationResponse{App:publicApp(app), Token:token})
		return
	}
	if len(parts)==2&&parts[1]=="policy"{s.replacePolicy(w,r,parts[0]);return}
 if len(parts) != 3 {
		write(w, 400, map[string]string{"error": "expected /v1/apps/{id}/allow|deny|approval-required/{operation}"})
		return
	}
	app, ok := s.st.GetApp(parts[0])
	if !ok {
		write(w, 404, map[string]string{"error": "app not found"})
		return
	}
	op := parts[2]
 if _,ok:=findOp(s.reg.Operations(),op);!ok{write(w,400,map[string]string{"error":"unknown operation"});return}
	switch parts[1] {
	case "grant-approval":
		if app.Status != "active" || app.PolicyRules != nil || app.ConnectorLocks != nil || federationApp(app.ID) {
			write(w, 409, map[string]string{"error":"requires an active local app with unmanaged operation grants"})
			return
		}
		for _, denied := range app.DeniedOperations {
			if denied == op {
				write(w, 409, map[string]string{"error":"explicit denial remains in effect"})
				return
			}
		}
		app.AllowedOperations = appendUnique(app.AllowedOperations, op)
		app.ApprovalRequired = appendUnique(app.ApprovalRequired, op)
	case "allow":
		app.AllowedOperations = appendUnique(app.AllowedOperations, op)
		// Explicit denial wins; an allow mutation does not remove it.
	case "deny":
		app.DeniedOperations = appendUnique(app.DeniedOperations, op)
	case "approval-required":
		app.ApprovalRequired = appendUnique(app.ApprovalRequired, op)
 case "undeny":app.DeniedOperations=remove(app.DeniedOperations,op)
	default:
		write(w, 400, map[string]string{"error": "unsupported app mutation"})
		return
	}
	app.PolicyRevision++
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
 ops,_,ok:=s.discoveryScope(w,r);if !ok{return}
 counts:=map[string]int{};for _,op:=range ops{counts[op.Provider]++}
 out:=[]map[string]any{};for _,p:=range s.reg.Providers(){if counts[p]>0{out=append(out,map[string]any{"provider":p,"operations":counts[p]})}}
	write(w, 200, out)
}
func (s *Server) connectorHealth(w http.ResponseWriter, r *http.Request) {
	if ok,_:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":"operator authorization required"});return}
 p := strings.TrimPrefix(r.URL.Path, "/v1/connectors/")
	c, ok := s.reg.Connector(p)
	if !ok {
		write(w, 404, map[string]string{"error": "connector not found"})
		return
	}
	if err := c.Health(r.Context()); err != nil {
		write(w, 503, map[string]string{"status": "down", "error": "connector health check failed"})
		return
	}
	write(w, 200, map[string]string{"provider": p, "status": "ok"})
}
func(s *Server) listOps(w http.ResponseWriter,r *http.Request){ops,_,ok:=s.discoveryScope(w,r);if ok{write(w,200,ops)}}
func (s *Server) getOp(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/v1/operations/")
	ops,_,authorized:=s.discoveryScope(w,r);if !authorized{return}
 if op, ok := findOp(ops, name); ok {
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
	if !decodeRequest(w, r, &req) {
		return
	}
	if len(req.FederationProof)!=0{write(w,403,model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"federation proof is internal only"});return}
	if claim := r.Header.Get("X-PUL-App"); claim != "" {
  if req.Caller.App!=""&&claim!=req.Caller.App{write(w,401,model.ExecutionResult{Status:model.ExecFailed,Error:"inconsistent app binding"});return}
  req.Caller.App=claim
 }
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	if ok, reason := s.authorizeExecution(r, req.Caller.App); !ok {
		write(w, http.StatusUnauthorized, model.ExecutionResult{Status: model.ExecFailed, Error: reason})
		return
	}
	req.Caller = model.Caller{App: req.Caller.App}
	ctx:=r.Context();if values:=r.Header.Values(telemetry.MCPHeader);len(values)==1{ctx=telemetry.WithMCPCorrelation(ctx,values[0])}
 res, code := s.executeWithIdempotency(ctx, req, started)
	write(w, code, res)
}

func (s *Server) executeWithIdempotency(ctx context.Context, req model.ExecutionRequest, started time.Time) (result model.ExecutionResult, code int) {
 defer func(){s.telemetry.RecordContext(ctx,req.Caller.App,result.ReceiptID,"execution",string(result.Status),started,time.Now())}()
 if !s.validFederationRequest(req,false){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"federation admission unavailable"},403}
 if federation.IsOutboundConnection(req.Connection)&&req.Environment==""{if app,ok:=s.st.GetApp(req.Caller.App);ok{req.Environment=app.Environment}}
	receiptID := ""
	if req.IdempotencyKey != "" {
		receiptID = executionReceiptIDs.next(time.Now().UnixNano())
		requestHash := model.RequestFingerprint(req)
		rec, exists, err := s.st.ReserveIdempotency(req.Caller.App, req.IdempotencyKey, receiptID, req.Operation, requestHash)
		if err != nil {
			if errors.Is(err,model.ErrEvidenceQuota){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"execution evidence quota reached"},507}
 return model.ExecutionResult{Status: model.ExecFailed,ProviderEffect:"not_attempted", Error: "execution reservation failed"}, http.StatusInternalServerError
		}
		if exists {
			if rec.Operation != req.Operation || rec.InputHash != requestHash {
				return model.ExecutionResult{Status: model.ExecFailed, ReceiptID: rec.ID, Error: "idempotency key already used for a different request"}, http.StatusConflict
			}
			code := http.StatusOK
			if rec.ExecutionStatus == model.ExecInProgress || rec.ExecutionStatus == model.ExecApprovalRequired {
				code = http.StatusAccepted
			} else if rec.ExecutionStatus == model.ExecUncertain { code = http.StatusConflict }
			if rec.ExecutionStatus==model.ExecSimulated&&rec.ErrorCode!=""{code=422}
   if (req.Mode=="mock"||req.Mode=="replay")&&rec.ExecutionStatus==model.ExecFailed{code=409}
   if req.Mode=="replay"&&req.FixtureNamespace==recording.Namespace&&rec.ExecutionStatus==model.ExecSimulated&&!s.recordedReplayStillAuthorized(req,rec){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"recording authorization or availability changed"},409}
   return model.ExecutionResult{Status:rec.ExecutionStatus, ReceiptID:rec.ID, ExecutionID:rec.ID, ApprovalID:rec.ApprovalID, ProviderEffect:rec.ProviderEffect, Mode:rec.Mode, Error:safeError(rec),ErrorCode:rec.ErrorCode},code
		}
	}
	return s.executeInternal(ctx, req, "none", started, receiptID)
}
func (s *Server) authorizeExecution(r *http.Request, appID string) (bool, string) {
 if federationApp(appID){return false,"peer application is not a local principal"}

	app, ok := s.st.GetApp(appID)
	if !ok || app.Status != "active" {
		return false, "invalid or inactive application"
	}
	if r.Header.Get("X-PUL-Admin-Token") != "" {
		return false, "operator credentials not accepted for execution"
	}
	if app.TokenHash == "" {
		if os.Getenv("PUL_ALLOW_LEGACY_TOKENLESS") == "true" && r.Header.Get("Authorization") == "" && r.Header.Get("X-PUL-App-Token") == "" {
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
		receiptID = executionReceiptIDs.next(time.Now().UnixNano())
	}
	op, ok := findOp(s.reg.Operations(), req.Operation)
	if !ok {
		return s.finish(req, model.Operation{Name:req.Operation}, model.PolicyDecision{Decision:"deny",Reason:"unknown operation"},receiptID,model.ExecFailed,"not_attempted","","unknown operation",nil,started,"none",404)
	}
	app, ok := s.st.GetApp(req.Caller.App)
	if !ok {
		return s.finish(req,op,model.PolicyDecision{Decision:"deny",Reason:"unknown app"},receiptID,model.ExecFailed,"not_attempted","","unknown app",nil,started,"none",403)
	}
	policyStarted:=time.Now()
 dec := s.executionPolicy(app,op,req)
 s.telemetry.RecordContext(ctx,req.Caller.App,receiptID,"policy",dec.Decision,policyStarted,time.Now())
	if dec.Decision != "allow" {
		return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","",dec.Reason,nil,started,"none",403)
	}
	if op.ExecutionMode=="catalog_only"{return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","","catalogue operation is not executable",nil,started,"none",403)}
 if err:=connector.ValidateInput(op,req.Input);err!=nil{return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","",err.Error(),nil,started,"none",400)}
 if (req.Mode != "" && req.Mode != "live" && req.Mode!="mock" && req.Mode!="replay") || (req.OperationVersion!="" && req.OperationVersion!="legacy-v1") || (req.Environment!="" && req.Environment!=app.Environment) {
		return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","","unsupported connection, mode, environment or operation version",nil,started,"none",400)
	}
 if federation.IsOutboundConnection(req.Connection)&&(req.Mode!="live"||req.IdempotencyKey==""||req.Environment==""||len(req.FederationProof)!=0){return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","","federation requires explicit live mode, environment and idempotency",nil,started,"none",400)}
 if req.Mode=="mock"||req.Mode=="replay"{return s.simulate(req,op,receiptID,started)}
 if op.ReviewDigest!=""&&op.Risk!=model.RiskRead&&req.IdempotencyKey==""{return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","","reviewed writes require idempotency key",nil,started,"none",400)}
 if req.FixtureNamespace!=""{return s.finish(req,op,dec,receiptID,model.ExecFailed,"not_attempted","","fixture namespace requires simulation mode",nil,started,"none",400)}
 if dec.ApprovalRequired {
  return s.queueApproval(ctx,req,op,receiptID,started)
 }
 return s.dispatch(ctx,req,op,dec,receiptID,started,"none")
}
// Provider payload is returned only to the authenticated executing caller.
// It is never serialized into evidence. Even nested "metadata" is untrusted.
func summary(_ map[string]any)string{return "provider response received"}

func (s *Server) buildReceipt(id string, req model.ExecutionRequest, op model.Operation, dec model.PolicyDecision, status model.ExecutionStatus, outSummary, errMsg string, started time.Time, approvalStatus string) model.Receipt {
	if approvalStatus == "" {
		approvalStatus = "none"
	}
	rec:=model.Receipt{SchemaVersion:1,ID:id,Timestamp:time.Now().UTC(),CreatedAt:started.UTC(),App:req.Caller.App,Operation:req.Operation,Risk:op.Risk,PolicyDecision:dec.Decision,PolicyReason:safePolicy(dec.Decision),ApprovalStatus:approvalStatus,ExecutionStatus:status,IdempotencyKey:req.IdempotencyKey,InputHash:model.RequestFingerprint(req),Connection:req.Connection,Mode:req.Mode,ConnectorVersion:s.connectorVersion(op),DurationMs:time.Since(started).Milliseconds()}
 if len(req.FederationProof)!=0{rec.FederationDigest=model.Digest(req.FederationProof)}
 if prior,ok:=s.st.GetReceipt(id);ok{if !prior.CreatedAt.IsZero(){rec.CreatedAt=prior.CreatedAt};if prior.FederationDigest!=""{rec.FederationDigest=prior.FederationDigest;rec.FederationEnvelope=prior.FederationEnvelope}}
 if app,ok:=s.st.GetApp(req.Caller.App);ok{rec.PolicyVersion=policy.Version(app)}
 if rec.Mode==""{rec.Mode="live"}
 if outSummary!=""{rec.OutputSummary="provider response received"}
 if errMsg!=""{rec.ErrorCode=errorCode(status,dec.Decision,errMsg);rec.Error=safeError(rec)}
 return rec
}
func(s *Server) listReceipts(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 items,ok:=s.receiptPage(w,r,app);if !ok{return}
 write(w,200,items)
}
func (s *Server) getReceipt(w http.ResponseWriter, r *http.Request) {
	appID := strings.TrimSpace(r.Header.Get("X-PUL-App"))
	if appID == "" {
		if ok, reason := s.authorizeAdmin(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": reason})
			return
		}
	} else if ok, reason := s.authorizeExecution(r, appID); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/receipts/")
 events:=strings.HasSuffix(id,"/events");if events{id=strings.TrimSuffix(id,"/events")}
	if rec, ok := s.st.GetReceipt(id); ok {
		if appID != "" && appID != rec.App {
			write(w, http.StatusForbidden, map[string]string{"error":"receipt belongs to another app"})
			return
		}
		w.Header().Set("Cache-Control","no-store")
 if events{rows,err:=s.st.ReceiptEvents(id);if err!=nil{write(w,500,map[string]string{"error":"evidence history unavailable"});return};if len(rows)>1000{write(w,409,map[string]string{"error":"event history exceeds response limit"});return};write(w,200,rows);return}
 write(w, 200, s.safeReceipt(rec))
		return
	}
	write(w, 404, map[string]string{"error":"not found"})
}
func (s *Server) listApprovals(w http.ResponseWriter, r *http.Request) {
	appID := strings.TrimSpace(r.URL.Query().Get("app"))
	if appID == "" {
		if ok, reason := s.authorizeAdmin(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": reason})
			return
		}
		write(w, 200, s.st.ListApprovals())
		return
	}
	if ok, reason := s.authorizeExecution(r, appID); !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": reason})
		return
	}
	filtered := make([]model.ApprovalRequest, 0)
	for _, approval := range s.st.ListApprovals() {
		if approval.App == appID {
			filtered = append(filtered, approval)
		}
	}
	write(w, 200, filtered)
}
type mcpCallRequest struct {
 FixtureNamespace string `json:"fixtureNamespace,omitempty"`
	Connection string `json:"connection,omitempty"`
	Mode string `json:"mode,omitempty"`
	Environment string `json:"environment,omitempty"`
	OperationVersion string `json:"operationVersion,omitempty"`
	Tool           string         `json:"tool"`
	Input          map[string]any `json:"input"`
	Caller         model.Caller   `json:"caller"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
}

func (s *Server) mcpTools(w http.ResponseWriter, r *http.Request) {
 ops,_,authorized:=s.discoveryScope(w,r);if !authorized{return}
	tools := []map[string]any{}
	for _, op := range ops {
 if op.ExecutionMode=="catalog_only"{continue}
		tools = append(tools, map[string]any{
			"name":          strings.ReplaceAll(op.Name, ".", "_"),
			"operation":     op.Name,
			"description":   op.Description,
			"risk":          op.Risk,
			"requiredInput": op.RequiredInput,
 "inputSchema":op.InputSchema,
		})
	}
	write(w, 200, map[string]any{"tools": tools})
}
func (s *Server) mcpCall(w http.ResponseWriter, r *http.Request) {
	var in mcpCallRequest
	if !decodeRequest(w, r, &in) {
		return
	}
	op := strings.ReplaceAll(in.Tool, "_", ".")
	for _, candidate := range s.reg.Operations() {
		if strings.ReplaceAll(candidate.Name, ".", "_") == in.Tool {
			op = candidate.Name
			break
		}
	}
	if claim := r.Header.Get("X-PUL-App"); claim != "" {
		if in.Caller.App != "" && claim != in.Caller.App {
			write(w, http.StatusUnauthorized, model.ExecutionResult{Status:model.ExecFailed, Error:"inconsistent app binding"})
			return
		}
		in.Caller.App = claim
	}
	req := model.ExecutionRequest{FixtureNamespace:in.FixtureNamespace,Operation:op,Input:in.Input,Caller:in.Caller,IdempotencyKey:in.IdempotencyKey,Connection:in.Connection,Mode:in.Mode,Environment:in.Environment,OperationVersion:in.OperationVersion}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	if ok, reason := s.authorizeExecution(r, req.Caller.App); !ok {
		write(w, http.StatusUnauthorized, model.ExecutionResult{Status: model.ExecFailed, Error: reason})
		return
	}
	req.Caller = model.Caller{App: req.Caller.App}
	res, code := s.executeWithIdempotency(r.Context(), req, time.Now())
	write(w, code, res)
}

func (s *Server) authorizeAdmin(r *http.Request) (bool, string) {
	expected := strings.TrimSpace(os.Getenv("PUL_ADMIN_TOKEN"))
	if expected == "" {
		return false, "admin API disabled; set PUL_ADMIN_TOKEN"
	}
	got := strings.TrimSpace(r.Header.Get("X-PUL-Admin-Token"))
	if r.Header.Get("Authorization") != "" || r.Header.Get("X-PUL-App-Token") != "" {
		return false, "application credentials not accepted for administration"
	}
	if len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		return false, "invalid admin token"
	}
 // The operator credential must not also be an application credential.
 for _,app:=range s.st.ListApps(){if app.TokenHash!=""&&subtle.ConstantTimeCompare([]byte(model.HashToken(got)),[]byte(app.TokenHash))==1{return false,"operator credential overlaps application credential"}}
	return true, "authenticated"
}

func (s *Server) adminIndex(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeAdmin(r); !ok {
		w.Header().Set("www-authenticate", "PUL token")
		http.Error(w, reason, http.StatusUnauthorized)
		return
	}
	w.Header().Set("content-type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html><head><title>PUL Admin</title><style>body{font-family:system-ui;margin:32px;max-width:1100px}button{margin:2px}.card{border:1px solid #ddd;border-radius:10px;padding:16px;margin:14px 0}pre{background:#111;color:#eee;padding:12px;overflow:auto;border-radius:8px}table{border-collapse:collapse;width:100%%}td,th{border-bottom:1px solid #eee;padding:6px;text-align:left}</style></head><body><h1>PUL Admin</h1><label>Operator token <input id="operator-token" type="password" autocomplete="off"></label><p>Minimal operator console for apps, connectors, operations, approvals and receipts.</p><div class="card"><h2>Runtime</h2><button onclick="load('/health')">Health</button><button onclick="load('/v1/apps')">Apps</button><button onclick="load('/v1/connectors')">Connectors</button><button onclick="load('/v1/operations')">Operations</button><button onclick="load('/v1/approvals')">Approvals</button><button onclick="load('/v1/receipts')">Receipts</button><button onclick="load('/mcp/tools')">MCP Tools</button></div><div class="card"><h2>Approval action</h2><input id="apr" placeholder="approval id"><button onclick="decide('approve')">Approve</button><button onclick="decide('reject')">Reject</button></div><pre id="out">Click a button to load runtime state.</pre><script>async function load(p){let h={'X-PUL-Admin-Token':document.getElementById('operator-token').value}; let r=await fetch(p,{headers:h}); out.textContent=JSON.stringify(await r.json(),null,2)} async function decide(a){let id=document.getElementById('apr').value; if(!id){alert('approval id required');return} let h={'X-PUL-Admin-Token':document.getElementById('operator-token').value}; let r=await fetch('/v1/approvals/'+id+'/'+a,{method:'POST',headers:h}); out.textContent=JSON.stringify(await r.json(),null,2)}</script></body></html>`)
}

func(s *Server) connectorCollisions(w http.ResponseWriter,r *http.Request){if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return};write(w,200,map[string]any{"collisions":s.reg.Collisions()})}
