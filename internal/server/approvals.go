package server

import (
 "context"
 "errors"
 "encoding/json"
 "net/http"
 "runtime/debug"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
 "github.com/vaibhav/pul/internal/telemetry"
)

const approvalTTL=15*time.Minute

// A clean VCS build has a reproducible revision. Without trusted build metadata,
// fail closed across restarts rather than let an old approval authorize changed code.
var approvalBuildIdentity=func()string{
 if info,ok:=debug.ReadBuildInfo();ok{revision:="";clean:=false;for _,v:=range info.Settings{switch v.Key{case "vcs.revision":revision=v.Value;case "vcs.modified":clean=v.Value=="false"}};if clean&&revision!=""{return revision}}
 return "process:"+model.GenerateToken()
}()
func(s *Server) connectorVersion(op model.Operation)string{return model.Digest([]any{"pul-connector-v1",s.approvalBuild,op})}

// App creation also accepts rules; strict parsing is implemented by the rule
// type. Replacing rules uses an array, including [] for deny-all.
func(s *Server) replacePolicy(w http.ResponseWriter,r *http.Request,id string){
 app,ok:=s.st.GetApp(id);if !ok{write(w,404,map[string]string{"error":"app not found"});return}
 var raw json.RawMessage
 if !decodeRequest(w,r,&raw){return}
 rules,err:=policy.DecodeRules(raw);if err!=nil{write(w,400,map[string]string{"error":"invalid policy rules"});return}
 if err=policy.ValidateRules(rules,s.reg.Operations());err!=nil{write(w,400,map[string]string{"error":err.Error()});return}
 app.PolicyRules=rules;app.PolicyRevision++
 if err=s.st.UpsertApp(app);err!=nil{write(w,500,map[string]string{"error":"policy persistence failed"});return}
 write(w,200,publicApp(app))
}
func(s *Server) queueApproval(ctx context.Context,req model.ExecutionRequest,op model.Operation,id string,started time.Time)(model.ExecutionResult,int){
 s.appMutation.Lock();defer s.appMutation.Unlock()
 app,ok:=s.st.GetApp(req.Caller.App)
 if !ok{return s.finish(req,op,model.PolicyDecision{Decision:"deny"},id,model.ExecFailed,"not_attempted","","app unavailable",nil,started,"none",403)}
 dec:=s.executionPolicy(app,op,req)
 if dec.Decision!="allow"||!dec.ApprovalRequired{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","policy changed; resubmit request",nil,started,"none",403)}
 if s.requireNamed&&req.Connection==""{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","versioned named connection required for approval",nil,started,"none",403)}
 _,version,err:=s.resolveConnector(ctx,req,op,app)
 if err!=nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","connection unavailable or not authorized",nil,started,"none",403)}
 now:=time.Now().UTC()
 a:=model.ApprovalRequest{FederationProof:req.FederationProof,ID:"apr_"+model.GenerateToken(),ReceiptID:id,App:req.Caller.App,Operation:req.Operation,Input:req.Input,IdempotencyKey:req.IdempotencyKey,Connection:req.Connection,Environment:req.Environment,Mode:req.Mode,OperationVersion:req.OperationVersion,Status:"pending",CreatedAt:now,ExpiresAt:now.Add(approvalTTL),PolicyVersion:policy.Version(app),ConnectorVersion:s.connectorVersion(op),ConnectionVersion:version}
 a.RequestDigest=a.Binding()
 rec:=s.buildReceipt(id,req,op,dec,model.ExecApprovalRequired,"approval pending","",started,"pending")
 rec.ApprovalID=a.ID;rec.ProviderEffect="not_attempted";rec.PolicyVersion=a.PolicyVersion
 s.attestReceipt(&rec)
 if err:=s.st.SaveApprovalAndReceipt(a,rec);err!=nil{if errors.Is(err,model.ErrEvidenceQuota){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"execution evidence quota reached"},507};return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,ProviderEffect:"not_attempted",Error:"approval persistence failed"},500}
 s.telemetry.RecordContext(ctx,req.Caller.App,id,"approval","pending",started,time.Now())
 return model.ExecutionResult{Status:model.ExecApprovalRequired,ReceiptID:id,ExecutionID:id,ApprovalID:a.ID,ProviderEffect:"not_attempted",Mode:req.Mode},202
}
func(s *Server) decideApproval(w http.ResponseWriter,r *http.Request){
 if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return}
 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/v1/approvals/"),"/")
 if len(parts)!=2||(parts[1]!="approve"&&parts[1]!="reject"&&parts[1]!="cancel"){write(w,400,map[string]string{"error":"invalid approval action"});return}
 // A decision endpoint never accepts replacement execution inputs. An empty
 // body or {} is retained for existing clients.
 if r.ContentLength!=0{var body map[string]json.RawMessage;if !decodeRequest(w,r,&body){return};if len(body)!=0{write(w,400,map[string]string{"error":"approval accepts no replacement input"});return}}
 s.appMutation.Lock()
 // Recheck operator role under the same admission lock as policy mutation.
 if ok,reason:=s.authorizeAdmin(r);!ok{s.appMutation.Unlock();write(w,401,map[string]string{"error":reason});return}
 a,ok:=s.st.GetApproval(parts[0]);if !ok{s.appMutation.Unlock();write(w,404,map[string]string{"error":"approval not found"});return}
 if a.Status!="pending"{s.appMutation.Unlock();write(w,409,map[string]string{"error":"approval already consumed"});return}
 req:=a.Request()
 op,opOK:=findOp(s.reg.Operations(),req.Operation)
 app,appOK:=s.st.GetApp(a.App)
 dec:=model.PolicyDecision{Decision:"deny",Reason:"approval invalid"}
 if opOK&&appOK{dec=s.executionPolicy(app,op,req)}
 now:=time.Now().UTC()
 next:=a;next.DecidedAt=&now;next.DecisionBy="local-operator-token"
 // All terminal non-dispatch decisions consume the pending approval atomically.
 stop:=func(status string,exec model.ExecutionStatus,reason string,code int){
  next.Status=status
  rec:=s.buildReceipt(a.ReceiptID,req,op,dec,exec,"",reason,now,status);rec.ApprovalID=a.ID;rec.PolicyVersion=a.PolicyVersion;rec.ProviderEffect="not_attempted"
  if original,ok:=s.st.GetReceipt(a.ReceiptID);ok{rec.InputHash=original.InputHash;rec.IdempotencyKey=original.IdempotencyKey}
  s.attestReceipt(&rec)
  err:=s.st.ClaimApproval(a,next,rec);s.appMutation.Unlock()
  if err!=nil{write(w,409,map[string]string{"error":"approval claim failed; no dispatch"});return}
  s.telemetry.Record(a.App,a.ReceiptID,"approval",status,now,time.Now())
  write(w,code,model.ExecutionResult{Status:exec,ReceiptID:a.ReceiptID,ApprovalID:a.ID,ProviderEffect:"not_attempted",Error:reason})
 }
 if a.ExpiresAt.IsZero()||!now.Before(a.ExpiresAt){stop("expired",model.ExecExpired,"approval expired; submit new request",409);return}
 if parts[1]=="reject"{stop("rejected",model.ExecRejected,"approval rejected",200);return}
 if parts[1]=="cancel"{stop("cancelled",model.ExecCancelled,"approval cancelled",200);return}
 prior,exists:=s.st.GetReceipt(a.ReceiptID)
 if !opOK||!appOK||dec.Decision!="allow"||!dec.ApprovalRequired||a.RequestDigest==""||a.RequestDigest!=a.Binding()||a.PolicyVersion!=policy.Version(app)||a.ConnectorVersion!=s.connectorVersion(op)||!exists||prior.ApprovalID!=a.ID||prior.InputHash!=model.RequestFingerprint(req)||prior.ExecutionStatus!=model.ExecApprovalRequired{
  stop("cancelled",model.ExecCancelled,"approval binding or current policy changed",409);return
 }
 c,version,err:=s.resolveConnector(r.Context(),req,op,app)
 if err!=nil||version!=a.ConnectionVersion{stop("cancelled",model.ExecCancelled,"connection changed or unavailable",409);return}
 if len(req.FederationProof)>0&&!s.validFederationRequest(req,true){stop("cancelled",model.ExecCancelled,"federation admission changed",409);return}
 if !time.Now().Before(a.ExpiresAt){stop("expired",model.ExecExpired,"approval expired",409);return}
 next.Status="approved"
 rec:=s.buildReceipt(a.ReceiptID,req,op,dec,model.ExecInProgress,"","",now,"approved")
 rec.ApprovalID=a.ID;rec.PolicyVersion=a.PolicyVersion;rec.ProviderEffect="attempted_unknown"
 // Linearization point: claim + dispatch intent committed together before any
 // provider action. Later revocation cannot undo already admitted dispatch.
 s.attestReceipt(&rec)
 err=s.st.ClaimApproval(a,next,rec)
 s.appMutation.Unlock()
 if err!=nil{write(w,409,map[string]string{"error":"approval claim failed; no dispatch"});return}
 s.telemetry.Record(a.App,a.ReceiptID,"approval","approved",now,time.Now())
 ctx:=r.Context();if len(req.FederationProof)>0{ctx=telemetry.WithFederationCorrelation(ctx,model.Digest(req.FederationProof))}
 res,code:=s.invokeConnector(ctx,c,req,op,dec,a.ReceiptID,now,"approved",version)
 if final,ok:=s.st.GetReceipt(a.ReceiptID);ok{
  if res.Status==model.ExecCompleted||res.Status==model.ExecSimulated{next.Status="executed"}else if res.Status==model.ExecUncertain{next.Status="uncertain"}else{next.Status="failed_after_approval"}
  if err:=s.st.UpdateApprovalAndReceipt(next,final);err!=nil{res=uncertain(a.ReceiptID,req.Mode);code=503}
 }else{res=uncertain(a.ReceiptID,req.Mode);code=503}
 res.ApprovalID=a.ID
 write(w,code,res)
}
